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
// replaces the session of the older one.
func (r *Runner) Open(ctx context.Context, conn Connection) error {
	release := r.stations.hold(conn.StationID)
	defer release()

	current, err := r.config.Store.Load(ctx, conn.StationID)
	if err == nil && current.ConnectionId == conn.ConnectionID {
		return nil
	}

	if err != nil && !errors.Is(err, ocppcore.ErrNoSession) {
		return fmt.Errorf(wrapLoad, err)
	}

	err = r.failCalls(ctx, current)
	if err != nil {
		return err
	}

	_, err = r.save(ctx, r.newSession(conn, current.Revision))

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
		err = r.failCalls(ctx, current)
		if err != nil {
			return err
		}
	}

	err = r.config.Store.Delete(ctx, conn.StationID, conn.ConnectionID)
	if err != nil && !errors.Is(err, ocppcore.ErrNoSession) {
		return fmt.Errorf("session: delete: %w", err)
	}

	return nil
}

// Frame handles one text frame that the station sent on conn, received at
// receivedAt: it applies the rules of [engine.Engine.Receive], saves the
// session, and then sends the frames that may go on the wire, in order.
//
// A CALL or SEND that was taken before on the same connection is a repeat of
// an at-least-once delivery. Frame applies it once, and sends the answer again
// only when it did not reach the Sender before. A CALLRESULT or CALLERROR goes
// to the caller of [Runner.Call] that waits for it.
//
// Frame ignores a frame with an unknown message type (OCPP-J section 4.1.3).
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

	if malformed, ok := errors.AsType[*engine.MalformedError](err); ok {
		err = r.write(ctx, conn, malformed.Reply)

		return handled(malformed, err)
	}

	if err != nil {
		return fmt.Errorf(wrapSession, err)
	}

	release := r.stations.hold(conn.StationID)
	defer release()

	seen, err := r.seen(ctx, conn, message)
	if err != nil {
		return err
	}

	current, err := r.session(ctx, conn)
	if err != nil {
		return err
	}

	current = r.expire(ctx, current)

	if seen {
		// The message was handled, but its answer may never have reached the
		// wire. Then it is still in the outbox.
		return r.saveAndFlush(ctx, conn, current)
	}

	return r.receive(ctx, conn, message, current, receivedAt)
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
			return r.config.Engine().Receive(ctx, current, message, receivedAt)
		},
	)
	if err != nil {
		return fmt.Errorf(wrapSession, err)
	}

	err = r.saveAndFlush(ctx, conn, step.Session, step.Taken...)

	// The CALL ended also when a frame above could not be sent, so its caller
	// gets the answer.
	err = errors.Join(
		err, r.write(ctx, conn, step.Refusal),
		r.reply(ctx, step.Answered.Caller, reply{
			Fault: "", Kind: "", Frame: message.Frame,
		}),
	)

	return handled(step.Fault, err)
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

// session returns the session of conn. When the store has none, for example
// after a restart with the in-memory store, it starts one: the frame shows
// that the connection is open.
func (r *Runner) session(
	ctx context.Context,
	conn Connection,
) (ocppcore.Session, error) {
	current, err := r.config.Store.Load(ctx, conn.StationID)

	switch {
	case errors.Is(err, ocppcore.ErrNoSession):
		return r.newSession(conn, current.Revision), nil
	case err != nil:
		return ocppcore.Session{}, fmt.Errorf(wrapLoad, err)
	case current.ConnectionId != conn.ConnectionID:
		return ocppcore.Session{}, fmt.Errorf(
			"session: %q connection %q: %w",
			conn.StationID, conn.ConnectionID, ErrOffline,
		)
	default:
		return current, nil
	}
}

// newSession returns the empty session of conn, which replaces the one with
// revision.
func (r *Runner) newSession(conn Connection, revision int64) ocppcore.Session {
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
		Revision:     revision,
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
		_ = r.reply(ctx, call.Caller, failed(
			fmt.Errorf("session: %s: %w", call.Action, ErrNoAnswer),
		))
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
	current, ready := current.Flush(r.config.Now())

	current, err := r.save(ctx, current, taken...)
	if err != nil {
		return err
	}

	written, sendErr := r.send(ctx, conn, ready)
	if !slices.ContainsFunc(written, isAnswer) {
		return sendErr
	}

	_, err = r.save(ctx, current.Written(written))

	return errors.Join(sendErr, err)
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
