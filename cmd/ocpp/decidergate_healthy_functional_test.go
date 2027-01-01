//go:build !unit && !integration

package main

import (
	"testing"
	"testing/synctest"
	"time"

	"google.golang.org/grpc/codes"
)

// A Decider that works has no answer "until the deadline of the calls that
// hang" (ADR 0048). After that it gets all of its calls again, together.
func TestDeciderGate_healthyAfterOthersHung(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		const burst = 10

		shared := newSharedGate()
		healthy := newDeciderGate(shared)
		hung := []*deciderGate{newDeciderGate(shared), newDeciderGate(shared)}
		hanging := make(chan struct{})

		// The healthy Decider answers, then is quiet for a while.
		ask(t.Context(), healthy, answers)
		time.Sleep(time.Minute)

		hang(t, hung, hanging)
		time.Sleep(deciderPatience)
		wantFull(t, healthy, noWait)
		close(hanging)
		synctest.Wait()

		results := make(chan codes.Code, burst)
		askAll(t, healthy, results, deciderWait)

		for range cap(results) {
			wantCode(t, results, codes.OK)
		}
	})
}

// One Decider hangs and does not fill the shared places. It gets one call at a
// time afterwards, also when no other call came in the meantime.
func TestDeciderGate_oneHangsWithoutWaiters(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		shared := newSharedGate()
		gate := []*deciderGate{newDeciderGate(shared)}
		hanging := make(chan struct{})

		hang(t, gate, hanging)

		for _, hung := range gate {
			wantFull(t, hung, deciderWait)
		}

		time.Sleep(deciderPatience)
		close(hanging)
		synctest.Wait()

		hanging = make(chan struct{})
		defer close(hanging)

		hang(t, gate, hanging)
		wantRunning(t, shared, len(gate))
	})
}
