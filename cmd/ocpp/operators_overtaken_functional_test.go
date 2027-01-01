//go:build !unit && !integration

package main

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/evcorehq/ocpp/apiserver"
	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/ocppqueue/memory"
)

// overtaken is a store where something happens right after the next lookup of a
// operator, before the core uses the result.
type overtaken struct {
	operator.Store

	mu    sync.Mutex
	after func()
}

func (o *overtaken) ByToken(
	ctx context.Context, hash operator.TokenHash,
) (operator.Operator, error) {
	found, err := o.Store.ByToken(ctx, hash)
	o.overtake()

	return found, err //nolint:wrapcheck // The test needs the same error.
}

func (o *overtaken) BySlug(
	ctx context.Context, slug operator.Slug,
) (operator.Operator, error) {
	found, err := o.Store.BySlug(ctx, slug)
	o.overtake()

	return found, err //nolint:wrapcheck // The test needs the same error.
}

// overtake lets the next thing happen, once.
func (o *overtaken) overtake() {
	o.mu.Lock()
	after := o.after
	o.after = func() {}
	o.mu.Unlock()

	after()
}

const overtakenID = "0190a5c8-0000-7000-8000-00000000000b"

const overtakenSlug = "acme"

// newOvertaken returns the cores of an engine with the operator acme, and the
// store that a change can overtake.
func newOvertaken(
	t *testing.T, decider string,
) (*operatorCores, *overtaken) {
	t.Helper()

	operators := newMemoryCore(memory.NewBroker().Open()).operators
	store := new(overtaken)
	store.Store, store.after = operators.config.Operators, func() {}
	operators.config.Operators = store

	err := store.Create(t.Context(), operator.Operator{
		ID: overtakenID, Name: "Acme", Slug: overtakenSlug,
		DeciderAddress: decider,
	}, operator.HashToken(apiToken))
	if err != nil {
		t.Fatal(err)
	}

	return operators, store
}

// A deleted operator leaves no core behind, also when a request of the operator
// looked its token up just before.
func TestOperatorCores_deletedDuringRequest(t *testing.T) {
	t.Parallel()

	operators, store := newOvertaken(t, "")
	store.after = func() {
		err := forgetting{Store: store, forget: operators.forget}.Delete(
			t.Context(), overtakenID,
		)
		if err != nil {
			t.Error(err)
		}
	}

	_, err := operators.Services(t.Context(), apiToken)
	if !errors.Is(err, apiserver.ErrUnknownToken) {
		t.Errorf("error %v, want ErrUnknownToken", err)
	}

	if operators.cores[overtakenID] != nil {
		t.Error("the core of the deleted operator is there again")
	}
}

// After SetOperatorDecider and the next message of a station, no request that
// began earlier brings the old Decider back.
func TestOperatorCores_deciderChangedDuringRequest(t *testing.T) {
	t.Parallel()

	testDeciderChanged(t, servicesOf)
}

// The same for a message of a station that began earlier.
func TestOperatorCores_deciderChangedDuringMessage(t *testing.T) {
	t.Parallel()

	testDeciderChanged(t, serverOf)
}

func testDeciderChanged(
	t *testing.T, early func(context.Context, *operatorCores) error,
) {
	t.Helper()

	const before, now = "before:9090", "now:9090"

	operators, store := newOvertaken(t, before)
	store.after = func() {
		_, err := store.SetDecider(t.Context(), overtakenID, now)

		// The next message of a station finds its server, and asks the
		// Decider later.
		err = errors.Join(err, serverOf(t.Context(), operators))
		if err != nil {
			t.Error(err)
		}
	}

	err := early(t.Context(), operators)
	if err != nil {
		t.Error(err)
	}

	got := operators.cores[overtakenID].csms.Load().address
	if got != now {
		t.Errorf("the core asks %s, want %s", got, now)
	}
}

// servicesOf looks up the APIs for a request.
func servicesOf(ctx context.Context, operators *operatorCores) error {
	_, err := operators.Services(ctx, apiToken)

	return err
}

// serverOf looks up the server for a message of a station.
func serverOf(ctx context.Context, operators *operatorCores) error {
	_, err := operators.Server(ctx, overtakenSlug)

	return err
}

// Requests, messages of stations and changes of the same operator run at once.
// The core that is left asks the Decider of the last change.
func TestOperatorCores_changesAtOnce(t *testing.T) {
	t.Parallel()

	const now = "now:9090"

	operators, store := newOvertaken(t, "before:9090")

	var running sync.WaitGroup

	again := func(work func() error) {
		running.Go(func() { repeat(t, work) })
	}
	again(func() error { return servicesOf(t.Context(), operators) })
	again(func() error { return serverOf(t.Context(), operators) })
	again(func() error {
		_, err := store.SetDecider(t.Context(), overtakenID, now)

		return err //nolint:wrapcheck // The test only reports it.
	})
	again(func() error {
		operators.forget(overtakenID)

		return nil
	})
	running.Wait()

	_, err := operators.Services(t.Context(), apiToken)
	if err != nil {
		t.Fatal(err)
	}

	got := operators.cores[overtakenID].csms.Load().address
	if got != now {
		t.Errorf("the core asks %s, want %s", got, now)
	}
}

// repeat does the work again and again, and reports its errors.
func repeat(t *testing.T, work func() error) {
	t.Helper()

	const rounds = 50

	for range rounds {
		err := work()
		if err != nil {
			t.Error(err)
		}
	}
}
