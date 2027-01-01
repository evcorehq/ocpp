// Package fault keeps the text of an internal fault, such as the error of a
// database, from the callers of the APIs. The program logs the text.
package fault

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// fault is an error with two texts: its own one for the log, and the one of
// its status for the caller.
type fault struct {
	error

	answer *status.Status
}

// New returns err with the status that the caller of an API gets instead: code
// and text. gRPC sends the status, and Error gives the text of err.
func New(err error, code codes.Code, text string) error {
	return fault{error: err, answer: status.New(code, text)}
}

// Ended returns the status of err, which wraps an error of a context. The
// context can be the one of the caller, or a timeout of the database or the
// queue. The text of such a timeout can name their address and user, so the
// caller does not get it.
func Ended(err error) error {
	if errors.Is(err, context.Canceled) {
		//nolint:wrapcheck // the status is the error of the API
		return status.FromContextError(context.Canceled).Err()
	}

	return New(err, codes.DeadlineExceeded, "no answer in time")
}

// Is reports whether err hides its text from the caller. An error that wraps
// one of [New] does not: gRPC then sends the text of the wrapper.
func Is(err error) bool {
	_, hidden := err.(fault) //nolint:errorlint // see the comment

	return hidden
}

// GRPCStatus returns what the caller gets.
func (f fault) GRPCStatus() *status.Status { return f.answer }

// Unwrap returns the hidden error.
func (f fault) Unwrap() error { return f.error }
