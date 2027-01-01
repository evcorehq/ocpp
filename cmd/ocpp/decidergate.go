package main

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	// maxDeciderCalls is how many calls to the Decider of one operator run at
	// once. Each one holds a receiver.
	maxDeciderCalls = receivers / 2
	// maxSharedCalls is how many calls to the Deciders of all operators run at
	// once. One Decider that hangs leaves places for the others, and many of
	// them leave receivers for the work that asks no Decider.
	maxSharedCalls = receivers * 3 / 4
	// deciderWait is how long a call waits for a place. It holds a receiver
	// meanwhile. A burst of calls to a Decider that answers within this time
	// loses none, because one answer comes for each waiting call.
	deciderWait = time.Second
	// deciderPatience is how long a Decider with every place taken may give no
	// answer. It is longer than a slow answer takes, and shorter than the
	// deadline of a call.
	deciderPatience = 5 * time.Second
)

// errNoTurn is the error of a call that the Decider did not get. The client
// reads its status.
var errNoTurn = status.Error(
	codes.ResourceExhausted, "too many calls wait for the Decider",
)

// deciderGate limits the calls that run at once on the Decider of one operator.
// A Decider that answers slowly gets as many calls as it has places. One that
// hangs gets one call at a time until it answers. The other calls get the
// answer of a Decider that is away (ADR 0017), and the receivers stay free for
// the other operators (ADR 0048).
type deciderGate struct {
	// shared limits the calls to all Deciders together. It is nil in the
	// shared gate itself.
	shared *deciderGate
	places chan struct{}
	// answered is when the Decider answered last. It is nil before the first
	// answer.
	answered atomic.Pointer[time.Time]
	// filled is when a call took the last free place. A call that finds no
	// place sees it, because filling is locked while a call takes one.
	filled  atomic.Pointer[time.Time]
	filling sync.Mutex
	// busy is true from a call that waited in vain until another one finds a
	// free place. Meanwhile, no call waits.
	busy atomic.Bool
	// stuck is true from the first call that got no place after
	// deciderPatience without an answer, until the Decider answers.
	stuck atomic.Bool
	// probe is locked while a call asks whether a stuck Decider is back.
	probe sync.Mutex
}

// newSharedGate returns the gate that the Deciders of all operators share.
func newSharedGate() *deciderGate {
	gate := new(deciderGate)
	gate.places = make(chan struct{}, maxSharedCalls)

	return gate
}

// newDeciderGate returns the gate of one Decider, in front of the shared one.
func newDeciderGate(shared *deciderGate) *deciderGate {
	gate := new(deciderGate)
	gate.shared = shared
	gate.places = make(chan struct{}, maxDeciderCalls)

	return gate
}

// call runs invoke, a call to the Decider, when it gets its turn. A Decider
// that hangs gets one call at a time.
func (g *deciderGate) call(ctx context.Context, invoke func() error) error {
	if g.stuck.Load() {
		if !g.probe.TryLock() {
			return errNoTurn //nolint:wrapcheck // it is ours.
		}
		defer g.probe.Unlock()

		return g.ask(ctx, invoke)
	}

	return g.ask(ctx, func() error {
		if g.stuck.Load() {
			// It waited while the Decider turned out to hang.
			return errNoTurn //nolint:wrapcheck // it is ours.
		}

		return invoke()
	})
}

// ask runs invoke when this gate and the shared one have a place for it.
func (g *deciderGate) ask(ctx context.Context, invoke func() error) error {
	return g.run(ctx, func() error {
		err := g.shared.run(ctx, invoke)
		if !errors.Is(err, errNoTurn) && !hasAnswered(err) {
			g.suspect()
		}

		return err
	})
}

// suspect finds out whether this Decider hangs, after a call to it ended
// without an answer: when calls wait for its places, or when it is among those
// that hold every shared place.
func (g *deciderGate) suspect() {
	if g.shared.busy.Load() {
		g.shared.patience()
	}

	if g.busy.Load() || g.shared.stuck.Load() {
		g.patience()
	}
}

// run runs invoke when this gate has a place for it, and notes an answer.
func (g *deciderGate) run(ctx context.Context, invoke func() error) error {
	if !g.enter(ctx) {
		return errNoTurn //nolint:wrapcheck // it is ours.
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
	if errors.Is(err, errNoTurn) {
		return false
	}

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
	if g.takeFree() {
		g.busy.Store(false)

		return true
	}

	g.patience()

	if g.busy.Load() || g.stuck.Load() {
		return false
	}

	return g.wait(ctx)
}

// takeFree takes a place when one is free, and notes when it was the last one.
func (g *deciderGate) takeFree() bool {
	g.filling.Lock()
	defer g.filling.Unlock()

	select {
	case g.places <- struct{}{}:
	default:
		return false
	}

	if len(g.places) == cap(g.places) {
		g.filled.Store(new(time.Now()))
	}

	return true
}

// wait takes the next free place. It gives up when ctx ends, or after
// deciderWait. Then the gate is busy, so that the next calls do not hold a
// receiver for that long again.
func (g *deciderGate) wait(ctx context.Context) bool {
	timer := time.NewTimer(deciderWait)
	defer timer.Stop()

	select {
	case g.places <- struct{}{}:
		return true
	case <-ctx.Done():
		return false
	case <-timer.C:
		g.busy.Store(true)

		return false
	}
}

// patience marks the gate as stuck when the Decider gave no answer for
// deciderPatience.
func (g *deciderGate) patience() {
	if g.rest() > noTime {
		return
	}

	g.stuck.Store(true)

	// An answer that came just now can have ended stuck before it began.
	if g.rest() > noTime {
		g.stuck.Store(false)
	}
}

// noTime is a wait that is over.
const noTime time.Duration = 0

// rest returns how long the Decider may still give no answer: deciderPatience
// from its last answer, or from when its places were full.
func (g *deciderGate) rest() time.Duration {
	rest := noTime

	for _, since := range []*time.Time{g.answered.Load(), g.filled.Load()} {
		if since != nil {
			rest = max(rest, deciderPatience-time.Since(*since))
		}
	}

	return rest
}

// leave gives the place back.
func (g *deciderGate) leave() {
	<-g.places
}
