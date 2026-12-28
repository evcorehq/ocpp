package session16

import (
	"context"
	"time"

	"github.com/evcorehq/ocpp16/chargepoint"
	"github.com/evcorehq/ocpp16j"
	"github.com/evcorehq/ocppcore"
)

// Sender writes a text frame to the Charge Point on a connection. The core
// of the engine implements it on top of the gateway.
type Sender interface {
	Send(ctx context.Context, conn Connection, frame []byte) error
}

// HandleFunc answers a CALL of a Charge Point received at receivedAt, with
// the CALLRESULT or CALLERROR to send. The message is always set; a
// non-nil error reports a fault of the Central System, which the Runner
// returns after it sent the answer. dispatch.Dispatcher.HandleCall, with a
// clock that returns receivedAt, is one.
type HandleFunc func(
	ctx context.Context,
	identity chargepoint.Identity,
	call ocpp16j.Call,
	receivedAt time.Time,
) (ocpp16j.Message, error)

// AnsweredFunc sees the CALLRESULT or CALLERROR that answers call, a CALL of
// the Central System. The Runner runs it before it saves the session, so
// what it stores is not lost when the process ends: the answer is delivered
// again. So the same answer can come twice, and AnsweredFunc must accept
// that. An error leaves the answer untaken.
type AnsweredFunc func(
	ctx context.Context,
	identity chargepoint.Identity,
	call ocppcore.PendingCall,
	answer ocpp16j.Message,
) error

// LockFunc keeps the frames of the Charge Point from being handled until
// unlock is called, so a CALL of the Central System never overtakes the
// answer to a CALL of the Charge Point that is still being handled
// (OCPP-J 1.6 section 4.1.1). The queue port of the engine gives one: the
// lock of its consumer, which every frame of the Charge Point already
// holds while it is handled. So only [Runner.Call] takes it; the frame
// path taking it again would wait for itself.
type LockFunc func(
	ctx context.Context,
	identity string,
) (unlock func(context.Context) error, err error)
