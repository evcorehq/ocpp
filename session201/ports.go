package session201

import (
	"context"
	"time"

	"github.com/evcorehq/ocpp201j"
	"github.com/evcorehq/ocppcore"
)

// Sender writes a text frame to the Charging Station on a connection. The core
// of the engine implements it on top of the gateway.
type Sender interface {
	Send(ctx context.Context, conn Connection, frame []byte) error
}

// HandleFunc answers a CALL of a Charging Station received at receivedAt, with
// the CALLRESULT or CALLERROR to send. The message is always set; a
// non-nil error reports a fault of the CSMS, which the Runner
// returns after it sent the answer. dispatch.Dispatcher.HandleCall, with a
// clock that returns receivedAt, is one.
type HandleFunc func(
	ctx context.Context,
	identity ocpp201j.ChargingStationIdentity,
	call ocpp201j.Call,
	receivedAt time.Time,
) (ocpp201j.Message, error)

// SendingFunc sees each CALL of the CSMS before the Runner puts it in the
// outbox, while it holds the Charging Station: no frame of the station is
// handled meanwhile. When it returns an error, the CALL is not sent, and
// [Runner.Call] returns that error.
type SendingFunc func(
	ctx context.Context,
	identity ocpp201j.ChargingStationIdentity,
	call ocpp201j.Call,
) error

// AnsweredFunc sees the CALLRESULT or CALLERROR that answers call, a CALL of
// the CSMS. The Runner runs it before it saves the session, so
// what it stores is not lost when the process ends: the answer is delivered
// again. So the same answer can come twice, and AnsweredFunc must accept
// that. An error leaves the answer untaken.
type AnsweredFunc func(
	ctx context.Context,
	identity ocpp201j.ChargingStationIdentity,
	call ocppcore.PendingCall,
	answer ocpp201j.Message,
) error

// LockFunc keeps the frames of the Charging Station from being handled until
// unlock is called, so a CALL of the CSMS never overtakes the
// answer to a CALL of the Charging Station that is still being handled
// (Part 4, section 4.1.1). The queue port of the engine gives one: the
// lock of its consumer, which every frame of the Charging Station already
// holds while it is handled. So only [Runner.Call] takes it; the frame
// path taking it again would wait for itself.
type LockFunc func(
	ctx context.Context,
	identity string,
) (unlock func(context.Context) error, err error)
