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
// token, before the core uses the result.
type overtaken struct {
	operator.Store

	after func()
}

func (o *overtaken) ByToken(
	ctx context.Context, hash operator.TokenHash,
) (operator.Operator, error) {
	found, err := o.Store.ByToken(ctx, hash)

	after := o.after
	o.after = func() {}

	after()

	return found, err //nolint:wrapcheck // The test needs the same error.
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
	store := &overtaken{
		Store: operators.config.Operators, after: func() {},
	}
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

	const before, now = "before:9090", "now:9090"

	operators, store := newOvertaken(t, before)
	store.after = func() {
		_, err := store.SetDecider(t.Context(), overtakenID, now)
		if err != nil {
			t.Error(err)
		}

		// The next message of a station finds its server, and asks the
		// Decider later.
		_, err = operators.Server(t.Context(), overtakenSlug)
		if err != nil {
			t.Error(err)
		}
	}

	services, err := operators.Services(t.Context(), apiToken)
	if err != nil || services == nil {
		t.Errorf("services %v, error %v", services, err)
	}

	got := operators.cores[overtakenID].csms.Load().address
	if got != now {
		t.Errorf("the message of the station goes to %s, want %s", got, now)
	}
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
	again(func() error {
		_, err := operators.Services(t.Context(), apiToken)

		return err
	})
	again(func() error {
		_, err := operators.Server(t.Context(), overtakenSlug)

		return err
	})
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
