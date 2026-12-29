package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/evcorehq/ocppcore"
	"github.com/evcorehq/ocppcore/engine"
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
// the CALL went out. It wraps the error of ctx when ctx ends first.
//
// After the timeout, and when ctx ends, the Runner takes back a CALL that still
// waits in the outbox, so the station does not act on a command that nobody
// waits for. A CALL on the wire cannot be taken back.
//
// It returns the errors of [engine.Engine.Send] for a CALL that the spec does
// not let the CSMS send.
func (r *Runner) Call(
	ctx context.Context,
	command Command,
) (engine.Message, error) {
	address, replies, stop := r.config.Exchange.Expect()
	defer stop()

	err := r.post(ctx, command.StationID, work{
		Until:       r.config.Now().Add(r.config.Timeout),
		Subprotocol: command.Subprotocol,
		Caller:      address, Cancel: "", Frame: command.Call.Frame,
	})
	if err != nil {
		return engine.Message{}, err
	}

	timer := time.NewTimer(r.config.Timeout)
	defer timer.Stop()

	select {
	case body := <-replies:
		return r.answer(command, body)
	case <-timer.C:
		err = fmt.Errorf("session: %s: %w", command.Call.Action, ErrNoAnswer)
	case <-ctx.Done():
		err = fmt.Errorf(wrapSession, ctx.Err())
	}

	return engine.Message{}, errors.Join(err, r.takeBack(ctx, command))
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

// takeBack asks for the end of a CALL that nobody waits for. It works also
// after ctx has ended.
func (r *Runner) takeBack(ctx context.Context, command Command) error {
	ctx, stop := context.WithTimeout(
		context.WithoutCancel(ctx), cancelTimeout,
	)
	defer stop()

	return r.post(ctx, command.StationID, work{
		Until: time.Time{}, Subprotocol: "", Caller: "",
		Cancel: command.Call.ID, Frame: nil,
	})
}

// Work does what [Runner.Call] of any instance posted for the station with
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

	if task.Cancel != "" {
		return r.cancel(ctx, stationID, task.Cancel)
	}

	if r.config.Now().After(task.Until) {
		return nil
	}

	err = r.enqueue(ctx, stationID, task)
	if err == nil || errors.Is(err, ocppcore.ErrConflict) {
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

	if current.Subprotocol != task.Subprotocol {
		return fmt.Errorf(wrapStation, stationID, ErrOffline)
	}

	call, err := r.config.Engine().Read(task.Subprotocol, task.Frame)
	if err != nil {
		return fmt.Errorf(wrapSession, err)
	}

	call.Caller = task.Caller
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

	current, err = r.config.Engine().Send(ctx, r.expire(ctx, current), call)
	if err != nil {
		return fmt.Errorf(wrapSession, err)
	}

	return r.saveAndFlush(ctx, connectionOf(current), current, taken)
}

// cancel takes a CALL that nobody waits for out of the outbox. It changes
// nothing when the CALL is on the wire already, or when the station has gone.
func (r *Runner) cancel(
	ctx context.Context,
	stationID, messageID string,
) error {
	current, err := r.load(ctx, stationID)
	if errors.Is(err, ErrOffline) {
		return nil
	}

	if err != nil {
		return err
	}

	current, err = current.Cancel(messageID)
	if errors.Is(err, ocppcore.ErrNoPendingCall) {
		return nil
	}

	if err != nil {
		return fmt.Errorf(wrapSession, err)
	}

	_, err = r.save(ctx, current)

	return err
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
