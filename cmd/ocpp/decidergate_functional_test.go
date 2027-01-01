//go:build !unit && !integration

package main

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// ask calls the Decider behind gate, which answers with invoke, and returns the
// status code and the time that it took.
func ask(
	ctx context.Context, gate *deciderGate, invoke func(context.Context) error,
) (codes.Code, time.Duration) {
	start := time.Now()
	err := gate.call(ctx, func() error { return invoke(ctx) })

	return status.Code(err), time.Since(start)
}

// noWait is the time that a call takes that does not wait.
const noWait time.Duration = 0

// answers is a Decider that answers at once.
func answers(context.Context) error { return nil }

// A Decider that hangs holds maxDeciderCalls receivers. The next message waits
// deciderWait, and the ones after it not at all, until the Decider answers. A
// call that ends without an answer changes nothing.
func TestDeciderGate_hangs(t *testing.T) {
	t.Parallel()
	synctest.Test(t, testHangs)
}

func testHangs(t *testing.T) {
	t.Helper()

	gate, hanging := newDeciderGate(newSharedGate()), make(chan error)

	for range maxDeciderCalls {
		go ask(t.Context(), gate, func(context.Context) error {
			return <-hanging
		})
	}

	synctest.Wait()
	wantFull(t, gate, deciderWait)
	wantFull(t, gate, noWait)
	time.Sleep(deciderPatience)
	wantFull(t, gate, noWait)

	hanging <- status.Error(codes.DeadlineExceeded, "")

	synctest.Wait()

	if !gate.stuck.Load() {
		t.Error("a deadline counts as an answer")
	}

	code, _ := ask(t.Context(), gate, answers)
	if code != codes.OK || gate.stuck.Load() {
		t.Errorf("after an answer: %s, want %s", code, codes.OK)
	}

	close(hanging)
}

// The time of a call counts for the next ones: a Decider that held every place
// for deciderPatience without an answer hangs, and no call waits for it again.
func TestDeciderGate_hungBeforeTheCall(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		gate, hanging := newDeciderGate(newSharedGate()), make(chan struct{})

		for range maxDeciderCalls {
			go ask(t.Context(), gate, silentUntil(hanging))
		}

		time.Sleep(deciderPatience)
		wantFull(t, gate, noWait)
		close(hanging)
	})
}

// wantFull checks that gate refuses a call after wait.
func wantFull(t *testing.T, gate *deciderGate, wait time.Duration) {
	t.Helper()

	code, took := ask(t.Context(), gate, answers)
	if code != codes.ResourceExhausted || took != wait {
		t.Errorf("call: %s after %v, want %s after %v",
			code, took, codes.ResourceExhausted, wait)
	}
}

// A Decider can need almost deciderPatience for each answer. It is slow, and
// does not hang: each call that finds a place gets its answer, also after
// others waited in vain (ADR 0048).
func TestDeciderGate_slow(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		const rounds = 4

		gate := newDeciderGate(newSharedGate())
		results := make(chan codes.Code, maxDeciderCalls)

		for range rounds {
			askAll(t, gate, results, deciderPatience-time.Millisecond)
			synctest.Wait()
			wantFull(t, gate, deciderWait)
			wantFull(t, gate, noWait)

			for range maxDeciderCalls {
				wantCode(t, results, codes.OK)
			}
		}

		if gate.stuck.Load() {
			t.Error("a slow Decider counts as one that hangs")
		}
	})
}

// A Decider that works loses no call of a burst, for example when every station
// boots after a power cut. As many calls come at once as the core has
// receivers, and each answer makes room for one that waits.
func TestDeciderGate_burst(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		gate := newDeciderGate(newSharedGate())
		results := make(chan codes.Code, receivers)

		askAll(t, gate, results, deciderWait-time.Millisecond)

		for range cap(results) {
			wantCode(t, results, codes.OK)
		}
	})
}

// askAll fills results with the status codes of calls that run together, each
// answered after wait.
func askAll(
	t *testing.T,
	gate *deciderGate,
	results chan<- codes.Code,
	wait time.Duration,
) {
	t.Helper()

	for range cap(results) {
		go func() {
			code, _ := ask(t.Context(), gate, slowly(wait))
			results <- code
		}()
	}
}

// slowly is a Decider that answers after some time.
func slowly(wait time.Duration) func(context.Context) error {
	return func(context.Context) error {
		time.Sleep(wait)

		return nil
	}
}

// A call does not wait longer than its context.
func TestDeciderGate_canceled(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		gate := newDeciderGate(newSharedGate())
		for range maxDeciderCalls {
			gate.takeFree()
		}

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		_, took := ask(ctx, gate, answers)
		if took != noWait || gate.stuck.Load() {
			t.Errorf("took %v, stuck %t; want an end at once",
				took, gate.stuck.Load())
		}
	})
}

// Deciders that hang together leave receivers free. While they hold every
// shared place, a call to another Decider waits deciderWait, and the ones
// after it not at all. When their calls end, each of them gets one call at a
// time, so that the other Decider gets all of its calls again.
func TestDeciderGate_manyHang(t *testing.T) {
	t.Parallel()
	synctest.Test(t, testManyHang)
}

func testManyHang(t *testing.T) {
	t.Helper()

	shared := newSharedGate()
	healthy := newDeciderGate(shared)
	hung := []*deciderGate{newDeciderGate(shared), newDeciderGate(shared)}
	hanging := make(chan struct{})

	hang(t, hung, hanging)
	wantRunning(t, shared, maxSharedCalls)
	wantFull(t, healthy, deciderWait)
	wantFull(t, healthy, noWait)
	time.Sleep(deciderPatience)

	close(hanging)
	synctest.Wait()

	hanging = make(chan struct{})
	defer close(hanging)

	hang(t, hung, hanging)
	wantRunning(t, shared, len(hung))

	code, took := ask(t.Context(), healthy, answers)
	if code != codes.OK || took != noWait {
		t.Errorf("other Decider: %s after %v, want %s at once",
			code, took, codes.OK)
	}
}

// hang fills every gate with calls that end without an answer when hanging
// closes.
func hang(t *testing.T, gates []*deciderGate, hanging <-chan struct{}) {
	t.Helper()

	for range maxDeciderCalls {
		for _, gate := range gates {
			go ask(t.Context(), gate, silentUntil(hanging))
		}
	}

	synctest.Wait()
}

// wantRunning checks how many calls run on all Deciders together.
func wantRunning(t *testing.T, shared *deciderGate, want int) {
	t.Helper()

	if len(shared.places) != want {
		t.Errorf("%d calls run, want %d", len(shared.places), want)
	}
}

// Two Deciders hang and hold every shared place, and none of their calls was
// refused. Each of them still gets one call at a time afterwards.
func TestDeciderGate_hangWithoutWaiters(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		shared := newSharedGate()
		first, second := newDeciderGate(shared), newDeciderGate(shared)
		hanging := make(chan struct{})

		hang(t, []*deciderGate{first}, hanging)

		for range maxSharedCalls - maxDeciderCalls {
			go ask(t.Context(), second, silentUntil(hanging))
		}

		synctest.Wait()
		wantFull(t, newDeciderGate(shared), deciderWait)
		time.Sleep(deciderPatience)
		close(hanging)
		synctest.Wait()

		hanging = make(chan struct{})
		defer close(hanging)

		both := []*deciderGate{first, second}
		hang(t, both, hanging)
		wantRunning(t, shared, len(both))
	})
}

// A call that waits for its turn while the Decider turns out to hang gets no
// turn, so that only one call at a time asks whether it is back.
func TestDeciderGate_waiterOfStuck(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		const waiters = 2

		gate, hanging := newDeciderGate(newSharedGate()), make(chan struct{})
		hang(t, []*deciderGate{gate}, hanging)

		go ask(t.Context(), gate, answers)

		time.Sleep(deciderPatience / waiters)

		results := make(chan codes.Code, waiters)

		for range cap(results) {
			go func() {
				code, _ := ask(t.Context(), gate, answers)
				results <- code
			}()
		}

		time.Sleep(deciderPatience / waiters)
		synctest.Wait()
		close(hanging)

		for range cap(results) {
			wantCode(t, results, codes.ResourceExhausted)
		}
	})
}

// silentUntil is a Decider whose calls end without an answer when hanging
// closes.
func silentUntil(hanging <-chan struct{}) func(context.Context) error {
	return func(context.Context) error {
		<-hanging

		return status.Error(codes.DeadlineExceeded, "")
	}
}
