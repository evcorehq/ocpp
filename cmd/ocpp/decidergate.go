package main

import (
	"context"
	"sync/atomic"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	// maxDeciderCalls is how many calls to the Decider of one operator run at
	// once. Each one holds a receiver.
	maxDeciderCalls = receivers / 2
	// deciderPatience is how long a call waits for a free place.
	deciderPatience = 500 * time.Millisecond
)

// deciderGate limits the calls that run at once on the Decider of one operator.
// A Decider that answers slowly gets the calls one after the other. One that
// hangs gets no more: those stations get the answer of a Decider that is away
// (ADR 0017), and the receivers stay free for the others.
type deciderGate struct {
	places chan struct{}
	// stuck is true from the first call that waited in vain until a call ends.
	stuck atomic.Bool
}

// newDeciderGate returns the gate of one Decider.
func newDeciderGate() *deciderGate {
	gate := new(deciderGate)
	gate.places = make(chan struct{}, maxDeciderCalls)

	return gate
}

// call is a [grpc.UnaryClientInterceptor].
func (g *deciderGate) call(
	ctx context.Context,
	method string,
	request, reply any,
	conn *grpc.ClientConn,
	invoke grpc.UnaryInvoker,
	options ...grpc.CallOption,
) error {
	if !g.enter(ctx) {
		//nolint:wrapcheck // an interceptor returns a status as it is.
		return status.Error(
			codes.ResourceExhausted, "too many calls wait for the Decider",
		)
	}
	defer g.leave()

	return invoke(ctx, method, request, reply, conn, options...)
}

// enter takes a place. It returns false when none gets free in time.
func (g *deciderGate) enter(ctx context.Context) bool {
	select {
	case g.places <- struct{}{}:
		return true
	default:
	}

	if g.stuck.Load() {
		return false
	}

	timer := time.NewTimer(deciderPatience)
	defer timer.Stop()

	select {
	case g.places <- struct{}{}:
		return true
	case <-timer.C:
		g.stuck.Store(true)
	case <-ctx.Done():
	}

	return false
}

// leave gives the place back.
func (g *deciderGate) leave() {
	<-g.places
	g.stuck.Store(false)
}
