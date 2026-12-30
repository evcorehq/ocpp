package main

import (
	"context"
	"sync/atomic"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	// maxDeciderCalls is how many calls to the Decider of one operator run at
	// once. Each one holds a receiver.
	maxDeciderCalls = receivers / 2
	// deciderPatience is how long a Decider with every place taken may give no
	// answer. It is longer than a slow answer takes, and shorter than the
	// deadline of a call.
	deciderPatience = 5 * time.Second
)

// deciderGate limits the calls that run at once on the Decider of one operator.
// A Decider that answers slowly gets the calls one after the other. One that
// hangs gets no more: those stations get the answer of a Decider that is away
// (ADR 0017), and the receivers stay free for the others.
type deciderGate struct {
	places chan struct{}
	// answered is when the Decider answered last. It is nil before the first
	// answer.
	answered atomic.Pointer[time.Time]
	// stuck is true from the first call that waited in vain until the Decider
	// answers.
	stuck atomic.Bool
}

// newDeciderGate returns the gate of one Decider.
func newDeciderGate() *deciderGate {
	gate := new(deciderGate)
	gate.places = make(chan struct{}, maxDeciderCalls)

	return gate
}

// call runs invoke, a call to the Decider, when there is a place for it.
func (g *deciderGate) call(ctx context.Context, invoke func() error) error {
	if !g.enter(ctx) {
		//nolint:wrapcheck // the client reads the status.
		return status.Error(
			codes.ResourceExhausted, "too many calls wait for the Decider",
		)
	}
	defer g.leave()

	err := invoke()
	if hasAnswered(err) {
		g.answered.Store(new(time.Now()))
		g.stuck.Store(false)
	}

	return err
}

// hasAnswered reports whether a call with err got an answer of the Decider.
func hasAnswered(err error) bool {
	//nolint:exhaustive // Every other code comes from the Decider.
	switch status.Code(err) {
	case codes.DeadlineExceeded, codes.Canceled, codes.Unavailable:
		return false
	default:
		return true
	}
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

	return g.wait(ctx)
}

// wait takes the next free place. It gives up when ctx ends, or when the
// Decider answers no call for deciderPatience.
func (g *deciderGate) wait(ctx context.Context) bool {
	timer := time.NewTimer(deciderPatience)
	defer timer.Stop()

	for {
		select {
		case g.places <- struct{}{}:
			return true
		case <-ctx.Done():
			return false
		case <-timer.C:
		}

		rest := g.patience()
		if rest <= noTime {
			return false
		}

		timer.Reset(rest)
	}
}

// patience is rest, and marks the gate as stuck when no time is left.
func (g *deciderGate) patience() time.Duration {
	rest := g.rest()
	if rest > noTime {
		return rest
	}

	g.stuck.Store(true)

	// An answer that came just now can have ended stuck before it began.
	rest = g.rest()
	if rest > noTime {
		g.stuck.Store(false)
	}

	return rest
}

// noTime is a wait that is over.
const noTime time.Duration = 0

// rest returns how long the Decider may still give no answer.
func (g *deciderGate) rest() time.Duration {
	answered := g.answered.Load()
	if answered == nil {
		return noTime
	}

	return deciderPatience - time.Since(*answered)
}

// leave gives the place back.
func (g *deciderGate) leave() {
	<-g.places
}
