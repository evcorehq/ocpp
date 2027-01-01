package session

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/evcorehq/ocppcore"
	"github.com/evcorehq/ocppcore/engine"
)

// cancelTimeout is how long Call tries to take back a CALL that nobody waits
// for any more.
const cancelTimeout = 5 * time.Second

// wakeRetry is the pause before the next try to wake a session, after a fault.
const wakeRetry = 5 * time.Second

// unset is the zero timeout: use the default.
const unset time.Duration = 0

// The formats of the errors of the package.
const (
	wrapSession = "session: %w"
	wrapLoad    = "session: load: %w"
	wrapSend    = "session: send: %w"
	wrapSeen    = "session: seen: %w"
	wrapStation = "session: %q: %w"
	wrapHandled = "%w: %w"
)

var (
	// ErrOffline reports that the station has no open connection with the
	// OCPP version. The CALL did not go out.
	ErrOffline = errors.New("station offline")
	// ErrNoAnswer reports that the station did not answer a CALL in time
	// (OCPP-J section 4.1.1), or that the connection closed before it
	// answered. The station may have run the CALL.
	ErrNoAnswer = errors.New("station did not answer")
	// ErrNotSent reports a CALL that had no turn on the wire within the
	// timeout, because an earlier CALL waited for its answer (OCPP-J section
	// 4.1.1). The CALL did not go out.
	ErrNotSent = errors.New("the CALL had no turn on the wire")
	// ErrInvalidAnswer reports an answer to a CALL that is no valid OCPP-J
	// message. The station may have run the CALL.
	ErrInvalidAnswer = errors.New("the answer of the station is not valid")
	// ErrHandled reports a fault of a frame that is fully handled: the
	// station got its answer, and the same frame again changes nothing. It
	// wraps the fault, for example an [*engine.MalformedError] or
	// [engine.ErrWrongSerialNumber].
	ErrHandled = errors.New("frame handled with a fault")
)

// Connection names one WebSocket connection of a station.
type Connection struct {
	// StationID is the station identity: the last segment of the URL path of
	// the connection (OCPP-J section 3.1.1). The Runner compares identities
	// without regard to case.
	StationID string
	// ConnectionID names the connection. The caller gives every connection a
	// new one.
	ConnectionID string
	// Subprotocol is the WebSocket subprotocol of the connection, for example
	// [engine.OCPP16]. It gives the OCPP version.
	Subprotocol string
}

// Config holds what a Runner needs.
type Config struct {
	// Engine returns the rules of the OCPP versions. The Runner asks for it
	// once for each message, so the program can replace the Deciders in it.
	Engine func() *engine.Engine
	// Store keeps the session of each connected station.
	Store ocppcore.SessionStore
	// Sender writes frames to the stations.
	Sender Sender
	// Receive surrounds the handling of each message of a station. Nil means
	// that nothing does.
	Receive ReceiveFunc
	// Exchange joins the instances of the program. Nil means that there is
	// one instance.
	Exchange Exchange
	// Timeout is how long a CALL in either direction waits for its answer.
	// Zero means [ocppcore.ResponseTimeout].
	Timeout time.Duration
	// Now returns the current time. Nil means time.Now.
	Now func() time.Time
}

// Runner runs the OCPP-J sessions of station connections. It is safe for
// concurrent use when its ports are. Use [New].
type Runner struct {
	stations stationLocks
	config   Config
	// waking holds the key of each station with a timer of wakeLater.
	waking sync.Map
}

// New returns a Runner with the given Config.
func New(config Config) *Runner {
	if config.Now == nil {
		config.Now = time.Now
	}

	if config.Timeout <= unset {
		config.Timeout = ocppcore.ResponseTimeout
	}

	if config.Receive == nil {
		config.Receive = justHandle
	}

	runner := new(Runner)

	if config.Exchange == nil {
		config.Exchange = &local{
			runner: runner, waiting: map[string]chan []byte{}, mu: sync.Mutex{},
		}
	}

	runner.config = config

	return runner
}

// justHandle is the ReceiveFunc that adds nothing.
func justHandle(
	ctx context.Context,
	_ Connection,
	_ engine.Message,
	handle func(context.Context) (engine.Step, error),
) (engine.Step, error) {
	return handle(ctx)
}

// Open starts the session of a connection. A second Open of the same
// connection keeps its session. A newer connection of the same station
// replaces the session of the older one, and ends the wait of the callers of
// [Runner.Call] as [Runner.Closed] does.
func (r *Runner) Open(ctx context.Context, conn Connection) error {
	release := r.stations.hold(conn.StationID)
	defer release()

	current, err := r.session(ctx, conn)
	if err != nil || current.Revision != noRevision {
		return err
	}

	_, err = r.save(ctx, current)

	return err
}

// Closed ends the session of a connection. Every caller of [Runner.Call] that
// waits for an answer from the station gets ErrNoAnswer, or ErrOffline when the
// CALL did not go out.
func (r *Runner) Closed(ctx context.Context, conn Connection) error {
	release := r.stations.hold(conn.StationID)
	defer release()

	current, err := r.config.Store.Load(ctx, conn.StationID)
	if err != nil && !errors.Is(err, ocppcore.ErrNoSession) {
		return fmt.Errorf(wrapLoad, err)
	}

	if current.ConnectionId == conn.ConnectionID {
		return r.end(ctx, current)
	}

	return r.forget(ctx, conn.StationID, conn.ConnectionID)
}

// Frame handles one text frame that the station sent on conn, received at
// receivedAt: it applies the rules of [engine.Engine.Receive], saves the
// session, and then sends the frames that may go on the wire, in order.
//
// Frame needs the session that [Runner.Open] started for conn. Without it,
// Frame changes nothing and returns an error that wraps
// [ocppcore.ErrNoSession]. The connection is then over in most cases: it
// closed, a newer one replaced it or the station was removed while this
// instance hung. A caller that knows that conn is still open calls Open, and
// then Frame again.
//
// A CALL or SEND that was taken before on the same connection is applied once.
// In OCPP 1.6 it is a repeat of an at-least-once delivery, and Frame sends the
// answer again only when it did not reach the Sender before. A station of OCPP
// 2.0.1 or 2.1 may send a CALL again with its message ID (Part 4, section
// 4.1.4), so it gets the answer again.
//
// A CALLRESULT or CALLERROR goes to the caller of [Runner.Call] that waits for
// it. When it is no valid OCPP-J message and its message ID can be read, the
// caller gets [ErrInvalidAnswer].
//
// Frame ignores a frame with an unknown message type (OCPP-J section 4.1.3).
// For such a frame, and for one that is no valid message, the result is never
// ErrNoSession.
//
// An error that wraps [ErrHandled] tells of a fault in a frame that needs no
// more work. After any other error, handle the same frame again.
func (r *Runner) Frame(
	ctx context.Context,
	conn Connection,
	frame []byte,
	receivedAt time.Time,
) error {
	message, err := r.config.Engine().Read(conn.Subprotocol, frame)
	if errors.Is(err, engine.ErrIgnored) {
		return nil
	}

	release := r.stations.hold(conn.StationID)
	defer release()

	if malformed, ok := errors.AsType[*engine.MalformedError](err); ok {
		err = errors.Join(
			r.endInvalid(ctx, conn, malformed),
			r.write(ctx, conn, malformed.Reply),
		)

		return handled(malformed, err)
	}

	if err != nil {
		return fmt.Errorf(wrapSession, err)
	}

	seen, err := r.seen(ctx, conn, message)
	if err != nil {
		return err
	}

	current, err := r.opened(ctx, conn)
	if err != nil {
		return err
	}

	current = r.expire(ctx, current)

	if seen {
		return r.repeat(ctx, conn, message, current)
	}

	return r.receive(ctx, conn, message, current, receivedAt)
}

// forget deletes the session of a connection and its message IDs.
func (r *Runner) forget(
	ctx context.Context,
	stationID, connectionID string,
) error {
	err := r.config.Store.Delete(ctx, stationID, connectionID)
	if err != nil && !errors.Is(err, ocppcore.ErrNoSession) {
		return fmt.Errorf("session: delete: %w", err)
	}

	return nil
}

// endInvalid ends the CALL of the CSMS that malformed answers, if any, and
// tells its caller.
func (r *Runner) endInvalid(
	ctx context.Context,
	conn Connection,
	malformed *engine.MalformedError,
) error {
	if malformed.AnswerTo == "" {
		return nil
	}

	current, err := r.opened(ctx, conn)
	if errors.Is(err, ocppcore.ErrNoSession) {
		// No CALL waits for the answer.
		return nil
	}

	if err != nil {
		return err
	}

	current, call, err := current.Resolve(malformed.AnswerTo)
	if err != nil {
		// No CALL waits for the answer (OCPP-J section 4.1.4).
		return nil //nolint:nilerr // The frame is dropped.
	}

	err = r.reply(ctx, call.Caller, failed(fmt.Errorf(
		"session: %s: %w: %w", call.Action, ErrInvalidAnswer, malformed,
	)))
	if err != nil {
		return err
	}

	return r.saveAndFlush(ctx, conn, current)
}

// repeat handles a message that was taken before. Its answer may still wait in
// the outbox, because it never reached the wire.
func (r *Runner) repeat(
	ctx context.Context,
	conn Connection,
	message engine.Message,
	current ocppcore.Session,
) error {
	current, err := r.config.Engine().Repeat(current, message)
	if err != nil {
		return fmt.Errorf(wrapSession, err)
	}

	return r.saveAndFlush(ctx, conn, current)
}

// receive applies a new message of the station to current.
func (r *Runner) receive(
	ctx context.Context,
	conn Connection,
	message engine.Message,
	current ocppcore.Session,
	receivedAt time.Time,
) error {
	step, err := r.config.Receive(ctx, conn, message,
		func(ctx context.Context) (engine.Step, error) {
			return r.config.Engine().Receive(
				NewContext(ctx, current), current, message, receivedAt,
			)
		},
	)
	if err != nil {
		return fmt.Errorf(wrapSession, err)
	}

	// The caller and the refusal come before the save: after it, a message that
	// is delivered again finds no CALL. Then the caller would get nothing, and
	// the station no CALLRESULTERROR (OCPP 2.1 Part 2, FR.06). A second reply
	// finds nobody.
	err = r.reply(ctx, step.Answered.Caller, reply{
		Fault: "", Kind: "", Frame: message.Frame,
	})
	if err != nil {
		return err
	}

	err = r.write(ctx, conn, step.Refusal)
	if err != nil {
		return handled(step.Fault, err)
	}

	dropped := make([]string, noCalls, len(step.Dropped))
	for _, call := range step.Dropped {
		dropped = append(dropped, call.Call.MessageId)
	}

	err = r.saveWithout(ctx, conn, step.Session, dropped, step.Taken...)
	if _, unsaved := errors.AsType[notSavedError](err); !unsaved {
		err = errors.Join(err, r.tellDropped(ctx, step.Dropped))
	}

	return handled(step.Fault, err)
}

// tellDropped gives the fault to the callers whose CALLs may no longer go out.
// Call it only after the session without the CALLs is saved: before that,
// another core can still send them.
func (r *Runner) tellDropped(
	ctx context.Context,
	dropped []engine.DroppedCall,
) error {
	errs := make([]error, noErrors, len(dropped))

	for _, each := range dropped {
		errs = append(errs, r.reply(ctx, each.Call.Caller, failed(each.Err)))
	}

	return errors.Join(errs...)
}

// handled returns the error of a frame with the given fault, whose session was
// saved and whose frames were sent with err.
func handled(fault, err error) error {
	if fault == nil {
		return err
	}

	if err != nil {
		return errors.Join(fault, err)
	}

	return fmt.Errorf(wrapHandled, ErrHandled, fault)
}

// write sends a frame to the station, if there is one.
func (r *Runner) write(
	ctx context.Context,
	conn Connection,
	frame []byte,
) error {
	if frame == nil {
		return nil
	}

	err := r.config.Sender.Send(ctx, conn, frame)
	if err != nil {
		return fmt.Errorf(wrapSend, err)
	}

	return nil
}

// seen reports whether message is a CALL or SEND that was taken before on
// conn. The answer to a CALL of the CSMS needs no such check: it ends its CALL
// once.
func (r *Runner) seen(
	ctx context.Context,
	conn Connection,
	message engine.Message,
) (bool, error) {
	if message.Kind != engine.KindCall && message.Kind != engine.KindSend {
		return false, nil
	}

	seen, err := r.config.Store.Seen(ctx, ocppcore.MessageKey{
		Identity:     conn.StationID,
		ConnectionId: conn.ConnectionID,
		Sender:       ocppcore.StationToCSMS,
		MessageId:    message.ID,
	})
	if err != nil {
		return false, fmt.Errorf(wrapSeen, err)
	}

	return seen, nil
}

// noRevision is the revision of a session that the store does not have.
const noRevision = 0

// opened returns the session that Open started for conn.
func (r *Runner) opened(
	ctx context.Context,
	conn Connection,
) (ocppcore.Session, error) {
	current, err := r.config.Store.Load(ctx, conn.StationID)
	if err != nil {
		return ocppcore.Session{}, fmt.Errorf(wrapLoad, err)
	}

	if current.ConnectionId != conn.ConnectionID {
		return ocppcore.Session{}, fmt.Errorf(
			"session: %s on %s: %w",
			conn.StationID, conn.ConnectionID, ocppcore.ErrNoSession,
		)
	}

	return current, nil
}

// session returns the session of conn. When the store has none, it returns a
// new one that is not saved. One of another connection ends first: conn has
// replaced it.
func (r *Runner) session(
	ctx context.Context,
	conn Connection,
) (ocppcore.Session, error) {
	current, err := r.config.Store.Load(ctx, conn.StationID)
	if errors.Is(err, ocppcore.ErrNoSession) {
		return r.newSession(conn), nil
	}

	if err != nil {
		return ocppcore.Session{}, fmt.Errorf(wrapLoad, err)
	}

	if current.ConnectionId == conn.ConnectionID {
		return current, nil
	}

	return r.newSession(conn), r.end(ctx, current)
}

// end ends the session of a connection that closed. A CALL in its outbox never
// went out, so the change of a password that it carries ends too. The callers
// hear that only after the save: before it, another core can still send one of
// the CALLs, or add one.
func (r *Runner) end(ctx context.Context, current ocppcore.Session) error {
	var err error

	ended, unsent := current, unsentCalls(current)
	for _, messageID := range unsent {
		current, err = current.Cancel(messageID)
		if err != nil {
			return fmt.Errorf(wrapSession, err)
		}
	}

	// Without the subprotocol, no core puts a CALL in the session after this
	// save (work.isFor). The save fails when another core changed the session
	// since, for example with one more CALL.
	current.Subprotocol = ""

	current, err = r.save(ctx, current)
	if err != nil {
		return err
	}

	discardErr := r.discard(ctx, current, unsent)

	err = r.failCalls(ctx, ended)
	if err != nil {
		return errors.Join(err, discardErr)
	}

	return errors.Join(
		discardErr, r.forget(ctx, current.Identity, current.ConnectionId),
	)
}

// noCalls is the length of a list of CALLs at its start.
const noCalls = 0

// unsentCalls returns the message IDs of the CALLs of the CSMS that wait in the
// outbox.
func unsentCalls(current ocppcore.Session) []string {
	unsent := make([]string, noCalls, len(current.Outbox))

	for _, out := range current.Outbox {
		if out.Call {
			unsent = append(unsent, out.MessageId)
		}
	}

	return unsent
}

// discard ends the change of a password or a security profile of each CALL that
// never went out. Call it only after current, without the CALLs, is saved:
// the other order can end the password of a CALL that another core sends, and
// then the station is locked out. The price is that a fault of the database
// between the two leaves the new password valid next to the old one, until the
// next change of the password.
func (r *Runner) discard(
	ctx context.Context,
	current ocppcore.Session,
	unsent []string,
) error {
	ctx = NewContext(ctx, current)
	errs := make([]error, noErrors, len(unsent))

	for _, messageID := range unsent {
		err := r.config.Engine().Discard(ctx, current.Identity, messageID)
		if err != nil {
			errs = append(errs, fmt.Errorf(wrapSession, err))
		}
	}

	return errors.Join(errs...)
}

// newSession returns the empty session of conn.
func (r *Runner) newSession(conn Connection) ocppcore.Session {
	var noCall ocppcore.PendingCall

	return ocppcore.Session{
		Identity:     conn.StationID,
		ConnectionId: conn.ConnectionID,
		Subprotocol:  conn.Subprotocol,
		ConnectedAt:  r.config.Now(),
		Timeout:      r.config.Timeout,
		ToStation:    noCall,
		FromStation:  nil,
		Outbox:       nil,
		Sent:         nil,
		Revision:     noRevision,
	}
}

// expire drops the CALLs that timed out and tells the callers of the CALLs of
// the CSMS. A caller that gets no reply stops waiting by itself.
func (r *Runner) expire(
	ctx context.Context,
	current ocppcore.Session,
) ocppcore.Session {
	current, expired := current.Expire(r.config.Now())

	for _, call := range expired {
		_ = r.reply(ctx, call.Caller, failed(noAnswer(call.Action)))
	}

	return current
}

// saveAndFlush takes the frames that may go on the wire, saves the session
// with the keys, sends the frames in order, and saves the session without the
// answers it sent. An answer that was not sent stays in the outbox, and the
// next saveAndFlush sends it.
func (r *Runner) saveAndFlush(
	ctx context.Context,
	conn Connection,
	current ocppcore.Session,
	taken ...ocppcore.MessageKey,
) error {
	return r.saveWithout(ctx, conn, current, nil, taken...)
}

// notSavedError is the error of saveAndFlush when no frame went out, because
// the session could not be saved.
type notSavedError struct{ error }

func (n notSavedError) Unwrap() error { return n.error }

// answersKeptError is the error of saveAndFlush when the session was saved and
// its frames went out, but the outbox still has the answers among them. The
// next saveAndFlush sends those again.
type answersKeptError struct{ error }

func (a answersKeptError) Unwrap() error { return a.error }

// changeOpenError is the error of saveAndFlush when the session was saved and
// its frames went out, but the change of a password of a CALL that did not go
// out stays open. See discard.
type changeOpenError struct{ error }

func (c changeOpenError) Unwrap() error { return c.error }

// saveWithout is saveAndFlush for a session that lost the unsent CALLs. It also
// takes out the CALLs whose caller has given up. Once the session is saved,
// none of them can go out, and their changes end.
func (r *Runner) saveWithout(
	ctx context.Context,
	conn Connection,
	current ocppcore.Session,
	unsent []string,
	taken ...ocppcore.MessageKey,
) error {
	now := r.config.Now()
	current, late := current.CancelLate(now)
	current, ready := current.Flush(now)

	current, err := r.save(ctx, current, taken...)
	if err != nil {
		return notSavedError{err}
	}

	r.wakeLater(ctx, current)

	unsent = append(unsent, r.tellLate(ctx, current, late)...)
	discardErr := r.discard(ctx, current, unsent)

	written, sendErr := r.send(ctx, conn, ready)
	if slices.ContainsFunc(written, isAnswer) {
		_, err = r.save(ctx, current.Written(written))
	}

	switch {
	case sendErr != nil:
		return errors.Join(sendErr, discardErr, err)
	case discardErr != nil:
		return changeOpenError{errors.Join(discardErr, err)}
	case err != nil:
		return answersKeptError{err}
	default:
		return nil
	}
}

// tellLate tells the callers of the late CALLs that these did not go out, and
// returns their message IDs. A caller that gets no reply stops waiting by
// itself.
func (r *Runner) tellLate(
	ctx context.Context,
	current ocppcore.Session,
	late []ocppcore.PendingCall,
) []string {
	messageIDs := make([]string, len(late))

	for index, call := range late {
		messageIDs[index] = call.MessageId
		_ = r.reply(ctx, call.Caller, failed(
			fmt.Errorf(wrapStation, current.Identity, ErrNotSent),
		))
	}

	return messageIDs
}

// send writes the frames in order, and returns those it wrote before the first
// fault.
func (r *Runner) send(
	ctx context.Context,
	conn Connection,
	frames []ocppcore.Outgoing,
) ([]ocppcore.Outgoing, error) {
	for index, out := range frames {
		err := r.write(ctx, conn, []byte(out.Frame))
		if err != nil {
			return frames[:index], err
		}
	}

	return frames, nil
}

// isAnswer reports whether out is a CALLRESULT or CALLERROR.
func isAnswer(out ocppcore.Outgoing) bool {
	return !out.Call
}

// isCall reports whether out is a CALL.
func isCall(out ocppcore.Outgoing) bool {
	return out.Call
}

func (r *Runner) save(
	ctx context.Context,
	current ocppcore.Session,
	taken ...ocppcore.MessageKey,
) (ocppcore.Session, error) {
	saved, err := r.config.Store.Save(ctx, current, taken...)
	if err != nil {
		return current, fmt.Errorf("session: save: %w", err)
	}

	return saved, nil
}

// key returns the key of a station identity: the identity in lower case, so
// identities compare without regard to case.
func key(stationID string) string {
	return strings.ToLower(stationID)
}

// noErrors is the length of a list of errors at its start.
const noErrors = 0

// failCalls tells the callers of a session that ends that their CALL gets no
// answer. The station may have run a CALL that went out, so its caller gets
// ErrNoAnswer. A CALL in the outbox never went out: ErrOffline.
func (r *Runner) failCalls(
	ctx context.Context,
	ended ocppcore.Session,
) error {
	waiting := ended.Unanswered()
	errs := make([]error, noErrors, len(waiting))

	for _, call := range waiting {
		fault := ErrOffline
		if !call.SentAt.IsZero() {
			fault = fmt.Errorf("the connection closed: %w", ErrNoAnswer)
		}

		errs = append(errs, r.reply(ctx, call.Caller, failed(
			fmt.Errorf(wrapStation, ended.Identity, fault),
		)))
	}

	return errors.Join(errs...)
}
