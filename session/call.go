package session

import (
	"context"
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
// connection closes, [ErrNoAnswer] when no answer comes within the timeout, and
// the error of ctx when ctx ends first. In the last two cases a CALL that still
// waits in the outbox never goes on the wire, so the station does not act on a
// command that nobody waits for. A CALL on the wire cannot be taken back.
//
// It returns the errors of [engine.Engine.Send] for a CALL that the spec does
// not let the CSMS send.
func (r *Runner) Call(
	ctx context.Context,
	command Command,
) (engine.Message, error) {
	wait := waitKey{
		station: key(command.StationID), messageID: command.Call.ID,
	}
	answers := r.waiters.add(wait)

	defer r.waiters.remove(wait)

	err := r.enqueue(ctx, command)
	if err != nil {
		return engine.Message{}, err
	}

	timer := time.NewTimer(r.config.Timeout)
	defer timer.Stop()

	select {
	case got := <-answers:
		return got.message, got.err
	case <-timer.C:
		err = fmt.Errorf("session: %s: %w", command.Call.Action, ErrNoAnswer)
	case <-ctx.Done():
		err = fmt.Errorf(wrapSession, ctx.Err())
	}

	return engine.Message{}, errors.Join(
		err, r.cancel(ctx, command.StationID, command.Call.ID),
	)
}

// enqueue puts the CALL in the outbox of the station's session and sends what
// may go on the wire, while it holds the station.
func (r *Runner) enqueue(ctx context.Context, command Command) error {
	return r.locked(ctx, command.StationID, func() error {
		current, err := r.load(ctx, command.StationID)
		if err != nil {
			return err
		}

		if current.Subprotocol != command.Subprotocol {
			return fmt.Errorf(wrapStation, command.StationID, ErrOffline)
		}

		current, err = r.config.Engine().Send(
			ctx, r.expire(current), command.Call,
		)
		if err != nil {
			return fmt.Errorf(wrapSession, err)
		}

		return r.saveAndFlush(ctx, connectionOf(current), current)
	})
}

// cancel takes a CALL that nobody waits for out of the outbox. It changes
// nothing when the CALL is on the wire already, or when the station has gone.
// It works also after ctx has ended.
func (r *Runner) cancel(
	ctx context.Context,
	stationID, messageID string,
) error {
	ctx, stop := context.WithTimeout(
		context.WithoutCancel(ctx), cancelTimeout,
	)
	defer stop()

	err := r.locked(ctx, stationID, func() error {
		current, err := r.load(ctx, stationID)
		if err != nil {
			return err
		}

		current, err = current.Cancel(messageID)
		if err != nil {
			return fmt.Errorf(wrapSession, err)
		}

		_, err = r.save(ctx, current)

		return err
	})
	if errors.Is(err, ErrOffline) ||
		errors.Is(err, ocppcore.ErrNoPendingCall) {
		return nil
	}

	return err
}

// locked runs work while it holds the station: across core instances with the
// LockFunc, and in this process.
func (r *Runner) locked(
	ctx context.Context,
	stationID string,
	work func() error,
) (err error) {
	if r.config.Lock != nil {
		unlock, lockErr := r.config.Lock(ctx, stationID)
		if lockErr != nil {
			return fmt.Errorf("session: lock: %w", lockErr)
		}

		defer func() { err = errors.Join(err, unlock(ctx)) }()
	}

	release := r.stations.hold(stationID)
	defer release()

	return work()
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
