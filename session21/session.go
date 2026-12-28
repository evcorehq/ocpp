package session21

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/evcorehq/ocpp21j"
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
	wrapSeen    = "session: seen: %w"
	wrapAction  = "session: %s: %w"
	wrapEncode  = "session: encode: %w"
	wrapSend    = "session: send: %w"
)

// The ErrorDescription and ErrorDetails of a CALLERROR that has none (Part
// 4, section 4.2.3, Table 7).
const (
	noDescription = ""
	noDetails     = "{}"
)

// unreadableId is the message ID of the CALLERROR for a CALL whose message ID
// cannot be read (Part 4, section 4.2.3).
const unreadableId = "-1"

// Subprotocol is the WebSocket subprotocol of OCPP 2.1 over JSON (Part
// 4, section 3.1.2).
const Subprotocol = "ocpp2.1"

var (
	// ErrOffline reports that the Charging Station has no open connection, or
	// that it closed before it answered.
	ErrOffline = errors.New("charging station offline")
	// ErrNoAnswer reports that the Charging Station did not answer a CALL in
	// time (Part 4, section 4.1.1).
	ErrNoAnswer = errors.New("charging station did not answer in time")
	// ErrMalformed reports a frame that is not a valid OCPP-J message. The
	// Runner drops it. When it is a CALL, the Charging Station gets a
	// CALLERROR, and when it is a CALLRESULT, a CALLRESULTERROR (Part 4,
	// section 4.2.3).
	ErrMalformed = errors.New("malformed OCPP-J frame")
	// ErrResultRefused reports a CALLRESULTERROR: the Charging Station could
	// not process a CALLRESULT of the CSMS (Part 4, section 4.2.3). It gets no
	// answer.
	ErrResultRefused = errors.New("charging station refused a CALLRESULT")
)

// errNoReply reports a HandleFunc that returned no message. The CALL is
// not taken, so its next delivery is handled again.
var errNoReply = errors.New("handler returned no answer")

// Connection names one WebSocket connection of a Charging Station.
type Connection struct {
	// Identity is the Charging Station identity: the last segment of the URL
	// path of the connection (Part 4, section 3.1.1). The Runner
	// compares identities without regard to case.
	Identity ocpp21j.ChargingStationIdentity
	// ConnectionId names the connection. The caller gives every connection
	// a new one.
	ConnectionId string
}

// Config holds what a Runner needs.
type Config struct {
	// Store keeps the session of each connected Charging Station.
	Store ocppcore.SessionStore
	// Sender writes frames to the Charging Stations.
	Sender Sender
	// Handle answers the CALLs of the Charging Stations.
	Handle HandleFunc
	// HandleSend takes the SEND messages of the Charging Stations. Nil means
	// that the Runner drops them.
	HandleSend SendFunc
	// Sending sees each CALL of the CSMS before it is sent. Nil means that
	// nothing needs to.
	Sending SendingFunc
	// Check checks the Payload of each CALLRESULT that answers a CALL of the
	// CSMS. A CALLRESULT with a fault gets a CALLRESULTERROR (Part 2, Generic
	// Requirements, FR.06), and still goes to the caller of [Runner.Call].
	// When the error is or wraps an [*ocpp21j.PayloadError], the
	// CALLRESULTERROR has its ErrorCode. dispatch.CheckResponse is one. Nil
	// means that no Payload is checked.
	Check func(action ocpp21j.Action, payload json.RawMessage) error
	// Answered sees each answer to a CALL of the CSMS. Nil means
	// that nothing but the caller of [Runner.Call] needs the answers.
	Answered AnsweredFunc
	// Lock holds a Charging Station across core instances while [Runner.Call]
	// sends a CALL. Nil means no such lock, for one core instance. In
	// either case the Runner orders the work of each Charging Station in its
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
	message ocpp21j.Message
	err     error
}

// waitKey names one CALL of the CSMS that a caller waits for.
type waitKey struct {
	identity  string
	messageId string
}

// stationLock orders the work on one Charging Station's session in the
// process. users counts the holders and waiters, so the Runner forgets
// the lock when nobody uses it.
type stationLock struct {
	users int
	mu    sync.Mutex
}

// Runner runs the OCPP-J sessions of Charging Station connections. It is safe
// for concurrent use when its ports are. Use [New].
type Runner struct {
	config  Config
	waiters map[waitKey]chan answer
	// stations holds a lock per Charging Station that is being worked on.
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
// same Charging Station replaces the session of the older one.
func (r *Runner) Open(ctx context.Context, conn Connection) error {
	release := r.hold(conn.Identity.Value())
	defer release()

	current, err := r.config.Store.Load(ctx, key(conn.Identity.Value()))
	if err == nil && current.ConnectionId == conn.ConnectionId {
		return nil
	}

	if err != nil && !errors.Is(err, ocppcore.ErrNoSession) {
		return fmt.Errorf(wrapLoad, err)
	}

	return r.save(ctx, r.newSession(conn))
}

// Closed ends the session of a connection. Every caller of [Runner.Call]
// that waits for an answer from the Charging Station gets ErrOffline.
func (r *Runner) Closed(ctx context.Context, conn Connection) error {
	release := r.hold(conn.Identity.Value())
	defer release()

	r.failWaiters(conn.Identity.Value())

	err := r.config.Store.Delete(
		ctx, key(conn.Identity.Value()), conn.ConnectionId,
	)
	if err != nil && !errors.Is(err, ocppcore.ErrNoSession) {
		return fmt.Errorf("session: delete: %w", err)
	}

	return nil
}

// Frame handles one text frame that the Charging Station sent on conn,
// received at receivedAt.
//
// A CALL gets its answer from the HandleFunc. A CALL that was taken before
// on the same connection is a repeat of an at-least-once delivery. Frame
// applies it once, and sends its answer again only when the answer did not
// reach the Sender before. A CALLRESULT or CALLERROR ends the CALL of the
// CSMS it answers and goes to the caller of [Runner.Call] that
// waits for it. Frame then sends the frames that may go on the wire, in
// order.
//
// Frame returns an error that wraps [ErrMalformed] for a frame that is
// not an OCPP-J message, after it answered a malformed CALL with a
// CALLERROR or a malformed CALLRESULT with a CALLRESULTERROR. It returns an
// error that wraps [ErrResultRefused] for a CALLRESULTERROR.
//
// Frame returns nil for a frame with an unknown MessageTypeId, which Part 4,
// section 4.1.3 says to ignore. A SEND goes to the SendFunc, once, and gets no
// answer: "The receiver SHALL NOT respond to a SEND message with a CALLRESULT
// or CALLERROR message" (Part 4, section 4.2.4).
func (r *Runner) Frame(
	ctx context.Context,
	conn Connection,
	frame []byte,
	receivedAt time.Time,
) error {
	msg, err := ocpp21j.Parse(frame)

	switch {
	case errors.Is(err, ocpp21j.ErrUnsupportedMessageType):
		return nil
	case err != nil:
		return errors.Join(
			fmt.Errorf("%w: %w", ErrMalformed, err),
			r.rejectMalformed(ctx, conn, err),
		)
	default:
	}

	switch msg := msg.(type) {
	case ocpp21j.Send:
		release := r.hold(conn.Identity.Value())
		defer release()

		return r.take(ctx, conn, msg, receivedAt)
	case ocpp21j.CallResultError:
		return fmt.Errorf(
			"session: messageId %q: %w: %s %q",
			msg.MessageId(), ErrResultRefused,
			msg.ErrorCode(), msg.ErrorDescription(),
		)
	case ocpp21j.Call:
		release := r.hold(conn.Identity.Value())
		defer release()

		return r.receive(ctx, conn, msg, receivedAt)
	default:
		release := r.hold(conn.Identity.Value())
		defer release()

		return r.resolve(ctx, conn, msg)
	}
}

// Call sends a CALL of the CSMS to the Charging Station and waits
// for its answer: a CALLRESULT or a CALLERROR. The caller builds the CALL,
// for example with outbound.NewCall, with a MessageId it has not used
// before on the connection (Part 4, section 4.1.4).
//
// The CALL waits in the outbox while another CALL of the CSMS
// is on the wire, so the CSMS keeps one CALL in flight (Part
// 4, section 4.1.1).
//
// Call returns an error that wraps [ErrOffline] at once when the Charge
// Point has no open connection, or later when it closes, [ErrNoAnswer]
// when no answer comes within the timeout, and the error of ctx when ctx
// ends first. In the last two cases a CALL that still waits in the outbox
// never goes on the wire, so the Charging Station does not act on a command
// that nobody waits for. A CALL on the wire cannot be taken back.
//
// The answer must reach this Runner. When another instance gets it, Call
// returns [ErrNoAnswer] after the timeout.
//
//nolint:ireturn // The answer is a CallResult or a CallError.
func (r *Runner) Call(
	ctx context.Context,
	station ocpp21j.ChargingStationIdentity,
	call ocpp21j.Call,
) (ocpp21j.Message, error) {
	identity := station.Value()
	wait := waitKey{
		identity:  key(identity),
		messageId: call.MessageId().String(),
	}
	answers := r.addWaiter(wait)

	defer r.removeWaiter(wait)

	err := r.enqueue(ctx, station, call)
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

	return nil, errors.Join(err, r.cancel(ctx, identity, call.MessageId()))
}

// rejectMalformed answers a message that ocpp21j rejected with parseErr with
// RpcFrameworkError: "Content of the call is not a valid RPC Request" (Part
// 4, section 4.3, Table 9). A CALL gets a CALLERROR. A CALLRESULT gets a
// CALLRESULTERROR, when its message ID can be read: only a CALLERROR may have
// the message ID "-1" (section 4.2.3). Every other frame gets nothing: "the
// system is allowed to drop the message" (section 4.2.3).
func (r *Runner) rejectMalformed(
	ctx context.Context,
	conn Connection,
	parseErr error,
) error {
	fault, ok := errors.AsType[*ocpp21j.ValidationError](parseErr)

	switch {
	case !ok:
		return nil
	case fault.MessageType == ocpp21j.MessageTypeCall:
		messageId, err := answerId(fault.MessageId)
		if err != nil {
			return err
		}

		return reject(ctx, r.config.Sender, conn, ocpp21j.NewCallError,
			messageId, ocpp21j.ErrorCodeRpcFrameworkError)
	case fault.MessageType == ocpp21j.MessageTypeCallResult &&
		fault.MessageId != nil:
		return reject(ctx, r.config.Sender, conn, ocpp21j.NewCallResultError,
			*fault.MessageId, ocpp21j.ErrorCodeRpcFrameworkError)
	default:
		return nil
	}
}

// reject sends the CALLERROR or CALLRESULTERROR that build returns, without a
// description or details.
func reject[M ocpp21j.Message](
	ctx context.Context,
	sender Sender,
	conn Connection,
	build func(
		ocpp21j.MessageId, ocpp21j.ErrorCode, string, json.RawMessage,
	) (M, error),
	messageId ocpp21j.MessageId,
	code ocpp21j.ErrorCode,
) error {
	reply, err := build(
		messageId, code, noDescription, json.RawMessage(noDetails),
	)
	if err != nil {
		return fmt.Errorf(wrapSession, err)
	}

	frame, err := json.Marshal(reply)
	if err != nil {
		return fmt.Errorf(wrapEncode, err)
	}

	err = sender.Send(ctx, conn, frame)
	if err != nil {
		return fmt.Errorf(wrapSend, err)
	}

	return nil
}

// checkResult sends a CALLRESULTERROR when msg is a CALLRESULT whose Payload
// breaks the spec: "The Charging Station/CSMS SHALL respond with a RPC
// Framework: CALLRESULTERROR" (Part 2, Generic Requirements, FR.06).
func (r *Runner) checkResult(
	ctx context.Context,
	conn Connection,
	call ocppcore.PendingCall,
	msg ocpp21j.Message,
) error {
	result, ok := msg.(ocpp21j.CallResult)
	if !ok || r.config.Check == nil {
		return nil
	}

	err := r.config.Check(ocpp21j.Action(call.Action), result.Payload())
	if err == nil {
		return nil
	}

	code := ocpp21j.ErrorCodeFormatViolation
	if fault, ok := errors.AsType[*ocpp21j.PayloadError](err); ok {
		code = fault.ErrorCode
	}

	return reject(ctx, r.config.Sender, conn, ocpp21j.NewCallResultError,
		result.MessageId(), code)
}

// answerId returns the message ID of the CALLERROR for a malformed CALL: that
// of the CALL, or "-1" when it cannot be read (Part 4, section 4.2.3).
func answerId(read *ocpp21j.MessageId) (ocpp21j.MessageId, error) {
	if read != nil {
		return *read, nil
	}

	messageId, err := ocpp21j.NewMessageId(unreadableId)
	if err != nil {
		// Unreachable: "-1" is a valid message ID.
		return ocpp21j.MessageId{}, fmt.Errorf(wrapSession, err)
	}

	return messageId, nil
}

// cancel takes a CALL that nobody waits for out of the outbox. It changes
// nothing when the CALL is on the wire already, or when the Charging Station
// has gone. It works also after ctx has ended.
func (r *Runner) cancel(
	ctx context.Context,
	identity string,
	messageId ocpp21j.MessageId,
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

		current, err = current.Cancel(messageId.String())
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

// locked runs work while it holds the Charging Station: across core instances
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

// enqueue puts the CALL in the outbox of the Charging Station's session and
// sends what may go on the wire, under the Charging Station's lock.
func (r *Runner) enqueue(
	ctx context.Context,
	station ocpp21j.ChargingStationIdentity,
	call ocpp21j.Call,
) error {
	return r.locked(ctx, station.Value(), func() error {
		current, err := r.load(ctx, station.Value())
		if err != nil {
			return err
		}

		err = r.sending(ctx, station, call)
		if err != nil {
			return err
		}

		current, err = r.add(current, call)
		if err != nil {
			return err
		}

		return r.saveAndFlush(ctx, current)
	})
}

// add returns current with call in its outbox.
func (r *Runner) add(
	current ocppcore.Session,
	call ocpp21j.Call,
) (ocppcore.Session, error) {
	frame, err := call.MarshalJSON()
	if err != nil {
		return current, fmt.Errorf(wrapEncode, err)
	}

	current, err = r.expire(current).Enqueue(
		call.MessageId().String(), call.Action().String(), string(frame),
	)
	if err != nil {
		return current, fmt.Errorf(wrapSession, err)
	}

	return current, nil
}

// sending shows call to the SendingFunc, if there is one.
func (r *Runner) sending(
	ctx context.Context,
	station ocpp21j.ChargingStationIdentity,
	call ocpp21j.Call,
) error {
	if r.config.Sending == nil {
		return nil
	}

	err := r.config.Sending(ctx, station, call)
	if err != nil {
		return fmt.Errorf("session: sending: %w", err)
	}

	return nil
}

// receive answers a CALL of the Charging Station.
func (r *Runner) receive(
	ctx context.Context,
	conn Connection,
	call ocpp21j.Call,
	receivedAt time.Time,
) error {
	messageKey := receivedKey(conn, call)

	seen, err := r.config.Store.Seen(ctx, messageKey)
	if err != nil {
		return fmt.Errorf(wrapSeen, err)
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
		call.MessageId().String(), call.Action().String(), receivedAt,
	)
	if err != nil {
		return fmt.Errorf(wrapSession, err)
	}

	reply, handleErr := r.config.Handle(
		ctx, conn.Identity, call, receivedAt,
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

	current, _, err = current.Answer(call.MessageId().String(), string(frame))
	if err != nil {
		return errors.Join(handleErr, fmt.Errorf(wrapSession, err))
	}

	return errors.Join(r.saveAndFlush(ctx, current, messageKey), handleErr)
}

// receivedKey names a message that the Charging Station sent on conn.
func receivedKey(
	conn Connection,
	message ocpp21j.Message,
) ocppcore.MessageKey {
	return ocppcore.MessageKey{
		Identity:     key(conn.Identity.Value()),
		ConnectionId: conn.ConnectionId,
		Sender:       ocppcore.StationToCSMS,
		MessageId:    message.MessageId().String(),
	}
}

// resolve ends the CALL of the CSMS that a CALLRESULT or
// CALLERROR answers, and hands the answer to the caller that waits for
// it. An answer to no CALL in flight, for example one that came after the
// timeout, is dropped (Part 4, section 4.1.4).
func (r *Runner) resolve(
	ctx context.Context,
	conn Connection,
	msg ocpp21j.Message,
) error {
	current, err := r.session(ctx, conn)
	if err != nil {
		return err
	}

	current = r.expire(current)

	current, call, err := current.Resolve(msg.MessageId().String())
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

	err = errors.Join(
		r.checkResult(ctx, conn, call, msg),
		r.saveAndFlush(ctx, current),
	)
	r.deliver(waitKey{
		identity: key(conn.Identity.Value()), messageId: call.MessageId,
	}, answer{message: msg, err: nil})

	return err
}

// answered shows the answer to call to the AnsweredFunc, if there is one.
func (r *Runner) answered(
	ctx context.Context,
	conn Connection,
	call ocppcore.PendingCall,
	msg ocpp21j.Message,
) error {
	if r.config.Answered == nil {
		return nil
	}

	err := r.config.Answered(
		ctx, conn.Identity, call, msg,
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
	current, err := r.config.Store.Load(ctx, key(conn.Identity.Value()))

	switch {
	case errors.Is(err, ocppcore.ErrNoSession):
		return r.newSession(conn), nil
	case err != nil:
		return ocppcore.Session{}, fmt.Errorf(wrapLoad, err)
	case current.ConnectionId != conn.ConnectionId:
		return ocppcore.Session{}, fmt.Errorf(
			"session: %q connection %q: %w",
			conn.Identity.Value(), conn.ConnectionId, ErrOffline,
		)
	default:
		return current, nil
	}
}

// load returns the session of the Charging Station, or ErrOffline.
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
// for the CALL of the CSMS.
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
	identity, err := ocpp21j.NewChargingStationIdentity(current.Identity)
	if err != nil {
		// Unreachable: the session comes from a Connection or a caller.
		return nil, fmt.Errorf(wrapSession, err)
	}

	conn := Connection{
		Identity: identity, ConnectionId: current.ConnectionId,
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
		Identity:     key(conn.Identity.Value()),
		ConnectionId: conn.ConnectionId,
		Subprotocol:  Subprotocol,
		ConnectedAt:  r.config.Now(),
		Timeout:      r.config.Timeout,
		ToStation:    noCall,
		FromStation:  nil,
		Outbox:       nil,
	}
}

// hold takes the in-process lock of the Charging Station and returns the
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

// failWaiters tells every caller that waits for the Charging Station that it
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

// key returns the key of a Charging Station identity: the identity in lower
// case, so identities compare without regard to case.
func key(identity string) string {
	return strings.ToLower(identity)
}
