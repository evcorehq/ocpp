package session

import (
	"context"

	"github.com/evcorehq/ocppcore"
)

// sessionKey is the key of the session in a context.
type sessionKey struct{}

// NewContext returns a context for the saves that belong to current: those of a
// message of its station, or of a CALL of the CSMS for it. The [Runner] gives
// it to the [engine.Engine].
//
// A store then refuses a save with [ocppcore.ErrConflict] when another instance
// saved the session since. The Runner saves the session last, so it meets the
// same conflict, and the queue brings the message again.
func NewContext(
	ctx context.Context,
	current ocppcore.Session,
) context.Context {
	return context.WithValue(ctx, sessionKey{}, current)
}

// FromContext returns the session of [NewContext], and whether ctx has one.
func FromContext(ctx context.Context) (ocppcore.Session, bool) {
	current, found := ctx.Value(sessionKey{}).(ocppcore.Session)

	return current, found
}
