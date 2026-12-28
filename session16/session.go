package session16

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/evcorehq/ocpp16/chargepoint"
	"github.com/evcorehq/ocpp16j"
	"github.com/evcorehq/ocppcore"
)

// unset is the zero Timeout of a Config: no timeout given.
const unset time.Duration = 0

// oneAnswer is the room of a waiter's channel: it gets one answer.
const oneAnswer = 1

// cancelTimeout bounds how long [Runner.Call] takes to give up a CALL.
const cancelTimeout = 5 * time.Second

// none is the count of users of a station lock that nobody holds.
const none = 0

// Error formats of the package.
const (
	wrapSession = "session: %w"
	wrapLoad    = "session: load: %w"
	wrapAction  = "session: %s: %w"
	wrapEncode  = "session: encode: %w"
	wrapSend    = "session: send: %w"
)

// The ErrorDescription and ErrorDetails of a CALLERROR that has none (OCPP-J
// 1.6 section 4.2.3, Table 6).
const (
	noDescription = ""
	noDetails     = "{}"
)

// Subprotocol is the WebSocket subprotocol of OCPP 1.6 over JSON (OCPP-J
// 1.6 section 3.1.2).
const Subprotocol = "ocpp1.6"

var (
	// ErrOffline reports that the Charge Point has no open connection, or
	// that it closed before it answered.
	ErrOffline = errors.New("charge point offline")
	// ErrNoAnswer reports that the Charge Point did not answer a CALL in
	// time (OCPP-J 1.6 section 4.1.1).
	ErrNoAnswer = errors.New("charge point did not answer in time")
	// ErrMalformed reports a frame that is not a valid OCPP-J message. The
	// Runner drops it. When it is a CALL and its UniqueId can be read, the
	// Charge Point gets a CALLERROR (OCPP-J 1.6 section 4.2.3).
	ErrMalformed = errors.New("malformed OCPP-J frame")
)

// errNoReply reports a HandleFunc that returned no message. The CALL is
// not taken, so its next delivery is handled again.
var errNoReply = errors.New("handler returned no answer")

// Connection names one WebSocket connection of a Charge Point.
type Connection struct {
	// Identity is the Charge Point identity: the last segment of the URL
	// path of the connection (OCPP-J 1.6 section 3.1.1). The Runner
	// compares identities without regard to case.
	Identity string
	// ConnectionId names the connection. The caller gives every connection
	// a new one.
	ConnectionId string
}

// Config holds what a Runner needs.
type Config struct {
	// Store keeps the session of each connected Charge Point.
	Store ocppcore.SessionStore
	// Sender writes frames to the Charge Points.
	Sender Sender
	// Handle answers the CALLs of the Charge Points.
	Handle HandleFunc
	// Answered sees each answer to a CALL of the Central System. Nil means
	// that nothing but the caller of [Runner.Call] needs the answers.
	Answered AnsweredFunc
	// Lock holds a Charge Point across core instances while [Runner.Call]
	// sends a CALL. Nil means no such lock, for one core instance. In
	// either case the Runner orders the work of each Charge Point in its
	// own process, so Open, Closed, Frame and Call never save over each
	// other's session.
	Lock LockFunc
	// Timeout is how long a CALL in either direction waits for its
	// answer. Zero means [ocppcore.ResponseTimeout].
	Timeout time.Duration
	// Now returns the current time. Nil means time.Now.
	Now func() time.Time
}

// answer is what a waiting [Runner.Call] gets: the CALLRESULT or
// CALLERROR, or the error that ended the wait.
type answer struct {
	message ocpp16j.Message
	err     error
}

// waitKey names one CALL of the Central System that a caller waits for.
type waitKey struct {
	identity  string
	messageId string
}

// stationLock orders the work on one Charge Point's session in the
// process. users counts the holders and waiters, so the Runner forgets
// the lock when nobody uses it.
type stationLock struct {
	users int
	mu    sync.Mutex
}

// Runner runs the OCPP-J sessions of Charge Point connections. It is safe
// for concurrent use when its ports are. Use [New].
type Runner struct {
	config  Config
	waiters map[waitKey]chan answer
	// stations holds a lock per Charge Point that is being worked on.
	stations map[string]*stationLock
	// mu guards waiters and stations.
	mu sync.Mutex
}

// New returns a Runner with the given Config.
func New(config Config) *Runner {
	if config.Now == nil {
		config.Now = time.Now
	}

	if config.Timeout <= unset {
		config.Timeout = ocppcore.ResponseTimeout
	}

	return &Runner{
		config:   config,
		waiters:  make(map[waitKey]chan answer),
		stations: make(map[string]*stationLock),
		mu:       sync.Mutex{},
	}
}

// Open starts the session of a connection, connected at now. A second
// Open of the same connection keeps its session. A newer connection of the
// same Charge Point replaces the session of the older one.
func (r *Runner) Open(ctx context.Context, conn Connection) error {
	release := r.hold(conn.Identity)
	defer release()

	current, err := r.config.Store.Load(ctx, key(conn.Identity))
	if err == nil && current.ConnectionId == conn.ConnectionId {
		return nil
	}

	if err != nil && !errors.Is(err, ocppcore.ErrNoSession) {
		return fmt.Errorf(wrapLoad, err)
	}

	return r.save(ctx, r.newSession(conn))
}

// Closed ends the session of a connection. Every caller of [Runner.Call]
// that waits for an answer from the Charge Point gets ErrOffline.
func (r *Runner) Closed(ctx context.Context, conn Connection) error {
	release := r.hold(conn.Identity)
	defer release()

	r.failWaiters(conn.Identity)

	err := r.config.Store.Delete(ctx, key(conn.Identity), conn.ConnectionId)
	if err != nil && !errors.Is(err, ocppcore.ErrNoSession) {
		return fmt.Errorf("session: delete: %w", err)
	}

	return nil
}

// Frame handles one text frame that the Charge Point sent on conn,
// received at receivedAt.
//
// A CALL gets its answer from the HandleFunc. A CALL that was taken before
// on the same connection is a repeat of an at-least-once delivery. Frame
// applies it once, and sends its answer again only when the answer did not
// reach the Sender before. A CALLRESULT or CALLERROR ends the CALL of the
// Central System it answers and goes to the caller of [Runner.Call] that
// waits for it. Frame then sends the frames that may go on the wire, in
// order.
//
// Frame returns an error that wraps [ErrMalformed] for a frame that is
// not an OCPP-J message, after it answered a malformed CALL with a
// CALLERROR, and nil for one with an unknown MessageTypeId, which OCPP-J
// 1.6 section 4.1.3 says to ignore.
func (r *Runner) Frame(
	ctx context.Context,
	conn Connection,
	frame []byte,
	receivedAt time.Time,
) error {
	msg, err := ocpp16j.Parse(frame)

	switch {
	case errors.Is(err, ocpp16j.ErrUnsupportedMessageType):
		return nil
	case err != nil:
		return errors.Join(
			fmt.Errorf("%w: %w", ErrMalformed, err),
			r.rejectMalformed(ctx, conn, err),
		)
	default:
	}

	release := r.hold(conn.Identity)
	defer release()

	if call, ok := msg.(ocpp16j.Call); ok {
		return r.receive(ctx, conn, call, receivedAt)
	}

	return r.resolve(ctx, conn, msg)
}

// Call sends a CALL of the Central System to the Charge Point and waits
// for its answer: a CALLRESULT or a CALLERROR. The caller builds the CALL,
// for example with outbound.NewCall, with a UniqueId it has not used
// before on the connection (OCPP-J 1.6 section 4.1.4).
//
// The CALL waits in the outbox while another CALL of the Central System
// is on the wire, so the Central System keeps one CALL in flight (OCPP-J
// 1.6 section 4.1.1).
//
// Call returns an error that wraps [ErrOffline] at once when the Charge
// Point has no open connection, or later when it closes, [ErrNoAnswer]
// when no answer comes within the timeout, and the error of ctx when ctx
// ends first. In the last two cases a CALL that still waits in the outbox
// never goes on the wire, so the Charge Point does not act on a command
// that nobody waits for. A CALL on the wire cannot be taken back.
//
// The answer must reach this Runner. When another instance gets it, Call
// returns [ErrNoAnswer] after the timeout.
//
//nolint:ireturn // The answer is a CallResult or a CallError.
func (r *Runner) Call(
	ctx context.Context,
	chargePoint chargepoint.Identity,
	call ocpp16j.Call,
) (ocpp16j.Message, error) {
	identity := string(chargePoint)
	wait := waitKey{
		identity:  key(identity),
		messageId: call.UniqueId().String(),
	}
	answers := r.addWaiter(wait)

	defer r.removeWaiter(wait)

	err := r.enqueue(ctx, identity, call)
	if err != nil {
		return nil, err
	}

	timer := time.NewTimer(r.config.Timeout)
	defer timer.Stop()

	select {
	case got := <-answers:
		return got.message, got.err
	case <-timer.C:
		err = fmt.Errorf(wrapAction, call.Action(), ErrNoAnswer)
	case <-ctx.Done():
		err = fmt.Errorf(wrapSession, ctx.Err())
	}

	return nil, errors.Join(err, r.cancel(ctx, identity, call.UniqueId()))
}

// rejectMalformed answers a CALL that ocpp16j rejected with parseErr with a
// CALLERROR FormationViolation: "not conform the PDU structure for Action"
// (OCPP-J 1.6 section 4.2.3). It sends nothing when the frame is not a CALL,
// or when its UniqueId could not be read.
func (r *Runner) rejectMalformed(
	ctx context.Context,
	conn Connection,
	parseErr error,
) error {
	fault, ok := errors.AsType[*ocpp16j.ValidationError](parseErr)
	if !ok || fault.MessageType != ocpp16j.MessageTypeCall ||
		fault.UniqueId == nil {
		return nil
	}

	reply, err := ocpp16j.NewCallError(
		*fault.UniqueId, ocpp16j.ErrorCodeFormationViolation,
		noDescription, json.RawMessage(noDetails),
	)
	if err != nil {
		return fmt.Errorf(wrapSession, err)
	}

	frame, err := reply.MarshalJSON()
	if err != nil {
		return fmt.Errorf(wrapEncode, err)
	}

	err = r.config.Sender.Send(ctx, conn, frame)
	if err != nil {
		return fmt.Errorf(wrapSend, err)
	}

	return nil
}

// cancel takes a CALL that nobody waits for out of the outbox. It changes
// nothing when the CALL is on the wire already, or when the Charge Point
// has gone. It works also after ctx has ended.
func (r *Runner) cancel(
	ctx context.Context,
	identity string,
	uniqueId ocpp16j.UniqueId,
) error {
	ctx, stop := context.WithTimeout(
		context.WithoutCancel(ctx), cancelTimeout,
	)
	defer stop()

	err := r.locked(ctx, identity, func() error {
		current, err := r.load(ctx, identity)
		if err != nil {
			return err
		}

		current, err = current.Cancel(uniqueId.String())
		if err != nil {
			return fmt.Errorf(wrapSession, err)
		}

		return r.save(ctx, current)
	})
	if errors.Is(err, ErrOffline) ||
		errors.Is(err, ocppcore.ErrNoPendingCall) {
		return nil
	}

	return err
}

// locked runs work while it holds the Charge Point: across core instances
// with the LockFunc, and in this process.
func (r *Runner) locked(
	ctx context.Context,
	identity string,
	work func() error,
) (err error) {
	if r.config.Lock != nil {
		unlock, lockErr := r.config.Lock(ctx, identity)
		if lockErr != nil {
			return fmt.Errorf("session: lock: %w", lockErr)
		}

		defer func() { err = errors.Join(err, unlock(ctx)) }()
	}

	release := r.hold(identity)
	defer release()

	return work()
}

// enqueue puts the CALL in the outbox of the Charge Point's session and
// sends what may go on the wire, under the Charge Point's lock.
func (r *Runner) enqueue(
	ctx context.Context,
	identity string,
	call ocpp16j.Call,
) error {
	return r.locked(ctx, identity, func() error {
		current, err := r.load(ctx, identity)
		if err != nil {
			return err
		}

		frame, err := call.MarshalJSON()
		if err != nil {
			return fmt.Errorf(wrapEncode, err)
		}

		current, err = r.expire(current).Enqueue(
			call.UniqueId().String(), call.Action().String(), string(frame),
		)
		if err != nil {
			return fmt.Errorf(wrapSession, err)
		}

		return r.saveAndFlush(ctx, current)
	})
}

// receive answers a CALL of the Charge Point.
func (r *Runner) receive(
	ctx context.Context,
	conn Connection,
	call ocpp16j.Call,
	receivedAt time.Time,
) error {
	messageKey := ocppcore.MessageKey{
		Identity:     key(conn.Identity),
		ConnectionId: conn.ConnectionId,
		Sender:       ocppcore.StationToCSMS,
		MessageId:    call.UniqueId().String(),
	}

	seen, err := r.config.Store.Seen(ctx, messageKey)
	if err != nil {
		return fmt.Errorf("session: seen: %w", err)
	}

	current, err := r.session(ctx, conn)
	if err != nil {
		return err
	}

	current = r.expire(current)

	if seen {
		// The CALL was handled, but its answer may never have reached the
		// wire. Then it is still in the outbox.
		return r.saveAndFlush(ctx, current)
	}

	current, err = current.Receive(
		call.UniqueId().String(), call.Action().String(), receivedAt,
	)
	if err != nil {
		return fmt.Errorf(wrapSession, err)
	}

	reply, handleErr := r.config.Handle(
		ctx, chargepoint.Identity(conn.Identity), call, receivedAt,
	)
	if reply == nil {
		return errors.Join(handleErr, fmt.Errorf(
			wrapAction, call.Action(), errNoReply,
		))
	}

	frame, err := reply.MarshalJSON()
	if err != nil {
		return errors.Join(handleErr, fmt.Errorf(wrapEncode, err))
	}

	current, _, err = current.Answer(call.UniqueId().String(), string(frame))
	if err != nil {
		return errors.Join(handleErr, fmt.Errorf(wrapSession, err))
	}

	return errors.Join(r.saveAndFlush(ctx, current, messageKey), handleErr)
}

// resolve ends the CALL of the Central System that a CALLRESULT or
// CALLERROR answers, and hands the answer to the caller that waits for
// it. An answer to no CALL in flight, for example one that came after the
// timeout, is dropped (OCPP-J 1.6 section 4.1.4).
func (r *Runner) resolve(
	ctx context.Context,
	conn Connection,
	msg ocpp16j.Message,
) error {
	current, err := r.session(ctx, conn)
	if err != nil {
		return err
	}

	current = r.expire(current)

	current, call, err := current.Resolve(msg.UniqueId().String())
	if errors.Is(err, ocppcore.ErrNoPendingCall) {
		return nil
	}

	if err != nil {
		return fmt.Errorf(wrapSession, err)
	}

	err = r.answered(ctx, conn, call, msg)
	if err != nil {
		return err
	}

	err = r.saveAndFlush(ctx, current)
	r.deliver(waitKey{identity: key(conn.Identity), messageId: call.MessageId},
		answer{message: msg, err: nil})

	return err
}

// answered shows the answer to call to the AnsweredFunc, if there is one.
func (r *Runner) answered(
	ctx context.Context,
	conn Connection,
	call ocppcore.PendingCall,
	msg ocpp16j.Message,
) error {
	if r.config.Answered == nil {
		return nil
	}

	err := r.config.Answered(
		ctx, chargepoint.Identity(conn.Identity), call, msg,
	)
	if err != nil {
		return fmt.Errorf("session: answered: %w", err)
	}

	return nil
}

// session returns the session of conn. When the store has none, for
// example after a restart with the in-memory store, it starts one: the
// frame shows the connection is open.
func (r *Runner) session(
	ctx context.Context,
	conn Connection,
) (ocppcore.Session, error) {
	current, err := r.config.Store.Load(ctx, key(conn.Identity))

	switch {
	case errors.Is(err, ocppcore.ErrNoSession):
		return r.newSession(conn), nil
	case err != nil:
		return ocppcore.Session{}, fmt.Errorf(wrapLoad, err)
	case current.ConnectionId != conn.ConnectionId:
		return ocppcore.Session{}, fmt.Errorf(
			"session: %q connection %q: %w",
			conn.Identity, conn.ConnectionId, ErrOffline,
		)
	default:
		return current, nil
	}
}

// load returns the session of the Charge Point, or ErrOffline.
func (r *Runner) load(
	ctx context.Context,
	identity string,
) (ocppcore.Session, error) {
	current, err := r.config.Store.Load(ctx, key(identity))
	if errors.Is(err, ocppcore.ErrNoSession) {
		return ocppcore.Session{}, fmt.Errorf(
			"session: %q: %w", identity, ErrOffline,
		)
	}

	if err != nil {
		return ocppcore.Session{}, fmt.Errorf(wrapLoad, err)
	}

	return current, nil
}

// expire drops the CALLs that timed out and tells the callers that wait
// for the CALL of the Central System.
func (r *Runner) expire(current ocppcore.Session) ocppcore.Session {
	current, expired := current.Expire(r.config.Now())

	for _, call := range expired {
		r.deliver(
			waitKey{identity: current.Identity, messageId: call.MessageId},
			answer{message: nil, err: fmt.Errorf(
				wrapAction, call.Action, ErrNoAnswer,
			)},
		)
	}

	return current
}

// saveAndFlush takes the frames that may go on the wire, saves the
// session with the keys, sends the frames in order, and saves the session
// without the answers it sent. An answer that was not sent stays in the
// outbox, and the next saveAndFlush sends it.
func (r *Runner) saveAndFlush(
	ctx context.Context,
	current ocppcore.Session,
	taken ...ocppcore.MessageKey,
) error {
	current, ready := current.Flush(r.config.Now())

	err := r.save(ctx, current, taken...)
	if err != nil {
		return err
	}

	written, sendErr := r.send(ctx, current, ready)
	if !slices.ContainsFunc(written, isAnswer) {
		return sendErr
	}

	return errors.Join(sendErr, r.save(ctx, current.Written(written)))
}

// send writes the frames in order, and returns those it wrote before the
// first fault.
func (r *Runner) send(
	ctx context.Context,
	current ocppcore.Session,
	frames []ocppcore.Outgoing,
) ([]ocppcore.Outgoing, error) {
	conn := Connection{
		Identity:     current.Identity,
		ConnectionId: current.ConnectionId,
	}

	for index, out := range frames {
		err := r.config.Sender.Send(ctx, conn, []byte(out.Frame))
		if err != nil {
			return frames[:index], fmt.Errorf(wrapSend, err)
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
) error {
	err := r.config.Store.Save(ctx, current, taken...)
	if err != nil {
		return fmt.Errorf("session: save: %w", err)
	}

	return nil
}

// noCall is the zero PendingCall: no CALL in flight.
var noCall ocppcore.PendingCall //nolint:gochecknoglobals // a zero value

func (r *Runner) newSession(conn Connection) ocppcore.Session {
	return ocppcore.Session{
		Identity:     key(conn.Identity),
		ConnectionId: conn.ConnectionId,
		Subprotocol:  Subprotocol,
		ConnectedAt:  r.config.Now(),
		Timeout:      r.config.Timeout,
		ToStation:    noCall,
		FromStation:  nil,
		Outbox:       nil,
	}
}

// hold takes the in-process lock of the Charge Point and returns the
// function that gives it back.
func (r *Runner) hold(identity string) func() {
	stationKey := key(identity)

	r.mu.Lock()

	station, ok := r.stations[stationKey]
	if !ok {
		station = &stationLock{users: none, mu: sync.Mutex{}}
		r.stations[stationKey] = station
	}

	station.users++
	r.mu.Unlock()

	station.mu.Lock()

	return func() {
		station.mu.Unlock()

		r.mu.Lock()

		station.users--
		if station.users == none {
			delete(r.stations, stationKey)
		}

		r.mu.Unlock()
	}
}

func (r *Runner) addWaiter(wait waitKey) <-chan answer {
	answers := make(chan answer, oneAnswer)

	r.mu.Lock()
	r.waiters[wait] = answers
	r.mu.Unlock()

	return answers
}

func (r *Runner) removeWaiter(wait waitKey) {
	r.mu.Lock()
	delete(r.waiters, wait)
	r.mu.Unlock()
}

// deliver hands got to the caller that waits for wait, if any.
func (r *Runner) deliver(wait waitKey, got answer) {
	r.mu.Lock()
	answers, ok := r.waiters[wait]
	delete(r.waiters, wait)
	r.mu.Unlock()

	if ok {
		answers <- got
	}
}

// failWaiters tells every caller that waits for the Charge Point that it
// went offline.
func (r *Runner) failWaiters(identity string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for wait, answers := range r.waiters {
		if wait.identity == key(identity) {
			answers <- answer{message: nil, err: fmt.Errorf(
				"session: %q: %w", identity, ErrOffline,
			)}

			delete(r.waiters, wait)
		}
	}
}

// key returns the key of a Charge Point identity: the identity in lower
// case, so identities compare without regard to case.
func key(identity string) string {
	return strings.ToLower(identity)
}
