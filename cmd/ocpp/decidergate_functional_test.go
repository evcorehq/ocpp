//go:build !unit && !integration

package main

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// ask calls the Decider behind gate, which answers with invoke, and returns the
// status code and the time that it took.
func ask(
	ctx context.Context, gate *deciderGate, invoke func(context.Context) error,
) (codes.Code, time.Duration) {
	start := time.Now()
	err := gate.call(ctx, "Authorize", nil, nil, nil,
		func(
			ctx context.Context, _ string, _, _ any,
			_ *grpc.ClientConn, _ ...grpc.CallOption,
		) error {
			return invoke(ctx)
		},
	)

	return status.Code(err), time.Since(start)
}

// noWait is the time that a call takes that does not wait.
const noWait time.Duration = 0

// answers is a Decider that answers at once.
func answers(context.Context) error { return nil }

// A Decider that hangs holds maxDeciderCalls receivers. The next message waits
// some seconds, and the ones after it not at all, until the Decider answers. A
// call that ends without an answer changes nothing.
func TestDeciderGate_hangs(t *testing.T) {
	t.Parallel()
	synctest.Test(t, testHangs)
}

func testHangs(t *testing.T) {
	t.Helper()

	gate, hanging := newDeciderGate(), make(chan error)

	for range maxDeciderCalls {
		go ask(t.Context(), gate, func(context.Context) error {
			return <-hanging
		})
	}

	synctest.Wait()
	wantFull(t, gate, deciderPatience)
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

// wantFull checks that gate refuses a call after wait.
func wantFull(t *testing.T, gate *deciderGate, wait time.Duration) {
	t.Helper()

	code, took := ask(t.Context(), gate, answers)
	if code != codes.ResourceExhausted || took != wait {
		t.Errorf("call: %s after %v, want %s after %v",
			code, took, codes.ResourceExhausted, wait)
	}
}

// A Decider that needs almost deciderPatience for each answer is slow, and does
// not hang: it answers every call, one after the other.
func TestDeciderGate_busy(t *testing.T) {
	t.Parallel()
	synctest.Test(t, testBusy)
}

func testBusy(t *testing.T) {
	t.Helper()

	const rounds = 4

	gate := newDeciderGate()
	results := make(chan codes.Code, rounds*maxDeciderCalls)

	for range cap(results) {
		go func() {
			code, _ := ask(t.Context(), gate, func(context.Context) error {
				time.Sleep(deciderPatience - time.Millisecond)

				return nil
			})
			results <- code
		}()
	}

	for range cap(results) {
		wantCode(t, results, codes.OK)
	}
}

// A call does not wait longer than its context.
func TestDeciderGate_canceled(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		gate := newDeciderGate()
		for range maxDeciderCalls {
			gate.places <- struct{}{}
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
