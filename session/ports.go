package session

import (
	"context"

	"github.com/evcorehq/ocppcore/engine"
)

// Sender writes a text frame to the station on a connection. The core
// implements it on top of the gateway link.
type Sender interface {
	// Send returns an error that wraps [ErrOffline] when conn is no longer
	// the open connection of its station.
	Send(ctx context.Context, conn Connection, frame []byte) error
}

// ReceiveFunc surrounds the handling of a message that the station sent on
// conn, for example to measure it. It calls handle once, and returns what
// handle returned. The Runner does not call it for a message that was
// delivered before.
type ReceiveFunc func(
	ctx context.Context,
	conn Connection,
	message engine.Message,
	handle func(context.Context) (engine.Step, error),
) (engine.Step, error)
