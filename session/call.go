package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/evcorehq/ocppcore"
	"github.com/evcorehq/ocppcore/engine"
	"github.com/evcorehq/ocppqueue"
)

// Command is a CALL of the CSMS for a station.
type Command struct {
	// StationID is the identity of the station.
	StationID string
	// Subprotocol gives the OCPP version of Call, as in [Connection].
	Subprotocol string
	// Call is the CALL, as [engine.Engine.Read] returns it. Its message ID
	// must not have been used before on the connection (OCPP-J section
	// 4.1.4).
	Call engine.Message
}

// Call sends a CALL of the CSMS to the station and waits for its answer: a
// CALLRESULT or a CALLERROR.
//
// The CALL waits in the outbox while another CALL of the CSMS is on the wire,
// so the CSMS keeps one CALL in flight (OCPP-J section 4.1.1).
//
// Call returns an error that wraps [ErrOffline] at once when the station has
// no open connection with the OCPP version of the CALL, or later when the
// connection closes before the CALL went out. The error wraps [ErrNoAnswer]
// when no answer comes within the timeout, or when the connection closes after
// the CALL went out. It wraps [ErrNotSent] when the CALL still waits in the
// outbox after the timeout, and [ErrInvalidAnswer] when the answer is no valid
// OCPP-J message. It wraps the [context.Cause] of ctx when ctx ends first.
//
// After the timeout, and when ctx ends, the Runner takes back a CALL that still
// waits in the outbox, so the station does not act on a command that nobody
// waits for. When this instance stops before that, another one takes the CALL
// back before it sends the next frame. A CALL on the wire cannot be taken back.
//
// It returns the errors of [engine.Engine.Send] for a CALL that the spec does
// not let the CSMS send.
func (r *Runner) Call(
	ctx context.Context,
	command Command,
) (engine.Message, error) {
	address, replies, stop := r.config.Exchange.Expect()
	defer stop()

	current, err := r.load(ctx, command.StationID)
	if err != nil {
		return engine.Message{}, err
	}

	err = r.post(ctx, command.StationID, work{
		ConnectionID: current.ConnectionId,
		Until:        r.config.Now().Add(r.config.Timeout),
		Subprotocol:  command.Subprotocol,
		Caller:       address, Cancel: "", Frame: command.Call.Frame,
	})

	// An Exchange that does the work at once gives its error too. This one is
	// of another CALL: the one of command waits for its turn or went out.
	_, queued := errors.AsType[changeOpenError](err)
	if err != nil && !queued {
		if ctx.Err() != nil {
			err = errors.Join(fmt.Errorf(wrapSession, context.Cause(ctx)), err)
		}

		// Nobody knows whether the work reached the queue, and the caller gets
		// an error. So the CALL must not go out later.
		return engine.Message{}, errors.Join(
			err, r.takeBack(ctx, command, nobody),
		)
	}

	timer := time.NewTimer(r.config.Timeout)
	defer timer.Stop()

	select {
	case body := <-replies:
		return r.answer(command, body)
	case <-timer.C:
		return r.giveUp(ctx, command, address, replies)
	case <-ctx.Done():
		return engine.Message{}, errors.Join(
			fmt.Errorf(wrapSession, context.Cause(ctx)),
			r.takeBack(ctx, command, nobody),
		)
	}
}

// nobody is the address of a caller that no longer waits.
const nobody = ""

// giveUp takes the CALL back after the timeout, and waits for a reply that
// tells whether it went out.
func (r *Runner) giveUp(
	ctx context.Context,
	command Command,
	address string,
	replies <-chan []byte,
) (engine.Message, error) {
	late := noAnswer(command.Call.Action)

	err := r.takeBack(ctx, command, address)
	if err != nil {
		return engine.Message{}, errors.Join(late, err)
	}

	timer := time.NewTimer(cancelTimeout)
	defer timer.Stop()

	select {
	case body := <-replies:
		return r.answer(command, body)
	case <-timer.C:
	case <-ctx.Done():
	}

	return engine.Message{}, late
}

// noAnswer returns the ErrNoAnswer of a CALL with the Action.
func noAnswer(action string) error {
	return fmt.Errorf(wrapSession, fmt.Errorf("%s: %w", action, ErrNoAnswer))
}

// answer returns what the reply body says about command.
func (r *Runner) answer(command Command, body []byte) (engine.Message, error) {
	var got reply

	err := json.Unmarshal(body, &got)
	if err != nil {
		return engine.Message{}, fmt.Errorf(wrapSession, err)
	}

	err = got.err()
	if err != nil {
		return engine.Message{}, err
	}

	message, err := r.config.Engine().Read(command.Subprotocol, got.Frame)
	if err != nil {
		return engine.Message{}, fmt.Errorf(wrapSession, err)
	}

	return message, nil
}

// takeBack asks for the end of a CALL whose caller stops waiting, with a reply
// to address. It works also after ctx has ended.
func (r *Runner) takeBack(
	ctx context.Context,
	command Command,
	address string,
) error {
	ctx, stop := context.WithTimeout(
		context.WithoutCancel(ctx), cancelTimeout,
	)
	defer stop()

	return r.post(ctx, command.StationID, work{
		ConnectionID: "", Until: time.Time{}, Subprotocol: "", Caller: address,
		Cancel: command.Call.ID, Frame: nil,
	})
}

// Work does what a Runner of any instance posted for the station with
// [Exchange.Post]. The same work twice has one effect.
//
// A fault of the CALL goes to its caller, and not into the error. After an
// error, do the same work again.
func (r *Runner) Work(
	ctx context.Context,
	stationID string,
	body []byte,
) error {
	var task work

	err := json.Unmarshal(body, &task)
	if err != nil {
		return fmt.Errorf("%w: work: %w", ErrHandled, err)
	}

	release := r.stations.hold(stationID)
	defer release()

	// The wait for the lock can be long, and a caller that has gone must not
	// send its CALL.
	if ctx.Err() != nil {
		return fmt.Errorf(wrapSession, context.Cause(ctx))
	}

	if task.Frame == nil {
		return r.wake(ctx, stationID, task)
	}

	err = r.enqueue(ctx, stationID, task)
	if err == nil || errors.Is(err, ocppcore.ErrConflict) {
		return err
	}

	if _, queued := errors.AsType[changeOpenError](err); queued {
		// The caller waits for the answer.
		return err
	}

	return r.reply(ctx, task.Caller, failed(err))
}

// enqueue puts the CALL in the outbox of the station's session and sends what
// may go on the wire.
func (r *Runner) enqueue(
	ctx context.Context,
	stationID string,
	task work,
) error {
	current, err := r.load(ctx, stationID)
	if err != nil {
		return err
	}

	if !task.isFor(current) {
		return fmt.Errorf(wrapStation, stationID, ErrOffline)
	}

	call, err := r.config.Engine().Read(task.Subprotocol, task.Frame)
	if err != nil {
		return fmt.Errorf(wrapSession, err)
	}

	call.Caller, call.Deadline = task.Caller, task.Until
	taken := ocppcore.MessageKey{
		Identity:     current.Identity,
		ConnectionId: current.ConnectionId,
		Sender:       ocppcore.CSMSToStation,
		MessageId:    call.ID,
	}

	// The CSMS uses each message ID once on a connection (OCPP-J section
	// 4.1.4), so a CALL that was taken before is the same work again.
	seen, err := r.config.Store.Seen(ctx, taken)
	if err != nil {
		return fmt.Errorf(wrapSeen, err)
	}

	if seen {
		return nil
	}

	if r.config.Now().After(task.Until) {
		return r.refuse(
			ctx, current, taken, fmt.Errorf(wrapStation, stationID, ErrNotSent),
		)
	}

	next, err := r.config.Engine().Send(
		NewContext(ctx, current), r.expire(ctx, current), call,
	)
	if err != nil {
		return r.refuse(ctx, current, taken, fmt.Errorf(wrapSession, err))
	}

	return r.queue(ctx, next, call, taken)
}

// refuse gives reason to the caller of a CALL that this core does not send, and
// ends the change of a password that it carries. An earlier try of the same
// work can have opened it, and left it open after an ErrConflict.
//
// First it saves that the CALL was taken, so that no other core can still send
// it. When another core took it before, the caller gets the answer from there.
func (r *Runner) refuse(
	ctx context.Context,
	current ocppcore.Session,
	taken ocppcore.MessageKey,
	reason error,
) error {
	saved, err := r.save(ctx, current, taken)
	if errors.Is(err, ocppcore.ErrDuplicateMessageId) {
		return nil
	}

	if err != nil {
		return errors.Join(reason, err)
	}

	return errors.Join(
		reason, r.discard(ctx, saved, []string{taken.MessageId}),
	)
}

// queue saves current, with call in its outbox, and that call was taken.
func (r *Runner) queue(
	ctx context.Context,
	current ocppcore.Session,
	call engine.Message,
	taken ocppcore.MessageKey,
) error {
	err := r.saveAndFlush(ctx, connectionOf(current), current, taken)
	if _, unsaved := errors.AsType[notSavedError](err); unsaved {
		return r.notSaved(ctx, err, current, taken)
	}

	// The CALL is as it must be: it is saved, and keeps its turn or went out.
	// Another CALL left its change open, so the error goes on, but not to the
	// caller.
	if _, queued := errors.AsType[changeOpenError](err); queued {
		return err
	}

	// An error of only the answers concerns no CALL.
	_, queued := errors.AsType[answersKeptError](err)
	if err != nil && !queued {
		// The caller gets the error, so the CALL must not go out later.
		return errors.Join(err, r.unqueue(ctx, current.Identity, call.ID))
	}

	return nil
}

// notSaved returns the error of a CALL that could not be saved, as err tells,
// and ends the change of a password that it carries.
//
// Another core can have taken the same CALL first. Then the CALL and its change
// belong to that core, also when the CALL still waits in the outbox, and the
// caller gets the answer from there. After an ErrConflict the queue brings the
// work again.
func (r *Runner) notSaved(
	ctx context.Context,
	err error,
	current ocppcore.Session,
	taken ocppcore.MessageKey,
) error {
	if errors.Is(err, ocppcore.ErrConflict) {
		return err
	}

	if errors.Is(err, ocppcore.ErrDuplicateMessageId) {
		return nil
	}

	seen, seenErr := r.config.Store.Seen(ctx, taken)
	if seenErr != nil {
		return errors.Join(err, fmt.Errorf(wrapSeen, seenErr))
	}

	if seen {
		return nil
	}

	return errors.Join(
		err, r.discard(ctx, current, []string{taken.MessageId}),
	)
}

// unqueue takes a CALL out of the outbox, if it is there, and ends the change
// of a password that it carries. The change of a CALL that left the outbox
// stays, also when the CALL has timed out or the station has a new connection
// since: the station may have it.
func (r *Runner) unqueue(
	ctx context.Context,
	stationID, messageID string,
) error {
	current, err := r.load(ctx, stationID)
	if err != nil {
		return err
	}

	without, err := current.Cancel(messageID)
	if err != nil {
		return nil //nolint:nilerr // It does not wait any more.
	}

	saved, err := r.save(ctx, without)
	if err != nil {
		return err
	}

	return r.discard(ctx, saved, []string{messageID})
}

// wake ends the CALLs that timed out, and sends the CALL that waits behind
// them. It takes the CALL that task names out of the outbox, and tells its
// caller whether it went out. The caller hears ErrNotSent only after the save:
// before it, another core can still send the CALL.
//
// A CALL on the wire stays until its answer or its deadline, also when its
// caller has gone: only then may the next one go out (OCPP-J section 4.1.1).
func (r *Runner) wake(
	ctx context.Context,
	stationID string,
	task work,
) error {
	current, err := r.load(ctx, stationID)
	if errors.Is(err, ErrOffline) {
		return r.reply(ctx, task.Caller, failed(err))
	}

	if err != nil {
		return err
	}

	outcome := ErrNotSent
	unsent := []string{task.Cancel}

	current, err = r.expire(ctx, current).Cancel(task.Cancel)
	if err != nil {
		outcome = ErrNoAnswer
		unsent = nil
	}

	err = r.saveWithout(ctx, connectionOf(current), current, unsent)
	if _, unsaved := errors.AsType[notSavedError](err); unsaved {
		return err
	}

	replyErr := r.reply(ctx, task.Caller, failed(
		fmt.Errorf(wrapStation, stationID, outcome),
	))
	if replyErr != nil {
		return errors.Join(err, replyErr)
	}

	if errors.Is(err, ErrOffline) {
		// The connection closed, and its CALLs with it.
		return nil
	}

	return err
}

// wakeLater wakes the session when the CALL in flight times out, if another
// CALL waits behind it. One timer for each station is enough: a later CALL has
// a later deadline, and each wake saves the session, which starts the next
// timer. A timer of an instance that stops is lost. The next instance that
// saves the session, for a message of the station or a command, starts its own.
func (r *Runner) wakeLater(ctx context.Context, current ocppcore.Session) {
	if current.ToStation.IsZero() ||
		!slices.ContainsFunc(current.Outbox, isCall) {
		return
	}

	r.wakeIn(
		ctx, current.Identity,
		current.ToStation.Deadline.Sub(r.config.Now()),
	)
}

// wakeIn wakes the session of the station after the wait, unless the station
// has a timer already. After a fault of the queue or the database it tries
// again, because nothing else may send the CALL that waits. A queue that the
// program closed never comes back, so then it stops.
func (r *Runner) wakeIn(
	ctx context.Context,
	stationID string,
	wait time.Duration,
) {
	station := key(stationID)

	_, armed := r.waking.LoadOrStore(station, struct{}{})
	if armed {
		return
	}

	time.AfterFunc(wait, func() {
		r.waking.Delete(station)

		waking, stop := context.WithTimeout(
			context.WithoutCancel(ctx), cancelTimeout,
		)
		defer stop()

		err := r.post(waking, stationID, work{
			ConnectionID: "", Until: time.Time{}, Subprotocol: "",
			Caller: nobody, Cancel: "", Frame: nil,
		})
		if err != nil && !errors.Is(err, ErrOffline) &&
			!errors.Is(err, ocppqueue.ErrClosed) {
			r.wakeIn(ctx, stationID, wakeRetry)
		}
	})
}

// load returns the session of the station, or ErrOffline.
func (r *Runner) load(
	ctx context.Context,
	stationID string,
) (ocppcore.Session, error) {
	current, err := r.config.Store.Load(ctx, stationID)
	if errors.Is(err, ocppcore.ErrNoSession) {
		return ocppcore.Session{}, fmt.Errorf(
			wrapStation, stationID, ErrOffline,
		)
	}

	if err != nil {
		return ocppcore.Session{}, fmt.Errorf(wrapLoad, err)
	}

	return current, nil
}

// connectionOf returns the connection of a session.
func connectionOf(current ocppcore.Session) Connection {
	return Connection{
		StationID:    current.Identity,
		ConnectionID: current.ConnectionId,
		Subprotocol:  current.Subprotocol,
	}
}
