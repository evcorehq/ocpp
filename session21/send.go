package session21

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/evcorehq/ocpp21j"
)

// SendFunc takes a SEND message of a Charging Station received at receivedAt.
// The Runner runs it once for each message, and returns its error: a SEND
// message gets no answer (Part 4, section 4.2.4).
// dispatch.Dispatcher.HandleSend, with a clock that returns receivedAt, is one.
type SendFunc func(
	ctx context.Context,
	identity ocpp21j.ChargingStationIdentity,
	message ocpp21j.Send,
	receivedAt time.Time,
) error

// take gives a SEND message to the SendFunc, unless it was taken before.
func (r *Runner) take(
	ctx context.Context,
	conn Connection,
	message ocpp21j.Send,
	receivedAt time.Time,
) error {
	if r.config.HandleSend == nil {
		return nil
	}

	messageKey := receivedKey(conn, message)

	seen, err := r.config.Store.Seen(ctx, messageKey)
	if err != nil {
		return fmt.Errorf(wrapSeen, err)
	}

	if seen {
		return nil
	}

	current, err := r.session(ctx, conn)
	if err != nil {
		return err
	}

	handleErr := r.config.HandleSend(ctx, conn.Identity, message, receivedAt)
	if handleErr != nil {
		handleErr = fmt.Errorf(wrapAction, message.Action(), handleErr)
	}

	return errors.Join(r.save(ctx, current, messageKey), handleErr)
}
