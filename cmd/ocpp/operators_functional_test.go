//go:build !unit && !integration

package main

import (
	"errors"
	"testing"

	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/ocppqueue/memory"
)

// A deleted operator leaves no core behind, and no connection to its Decider.
// A delete that the store refuses changes nothing.
func TestForgetting_Delete(t *testing.T) {
	t.Parallel()

	const operatorID = "0190a5c8-0000-7000-8000-00000000000a"

	operators := newMemoryCore(memory.NewBroker().Open()).operators
	created := operator.Operator{
		ID: operatorID, Name: "Acme", Slug: "acme", DeciderAddress: "",
	}

	err := operators.config.Operators.Create(
		t.Context(), created, operator.HashToken(apiToken),
	)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	_, err = operators.Server(t.Context(), string(created.Slug))
	if err != nil {
		t.Fatalf("Server: %v", err)
	}

	store := forgetting{
		Store: operators.config.Operators, forget: operators.forget,
	}

	err = store.Delete(t.Context(), "unknown")
	if !errors.Is(err, operator.ErrUnknown) {
		t.Errorf("Delete of an unknown one: %v, want ErrUnknown", err)
	}

	if operators.cores[operatorID] == nil {
		t.Error("the core of the operator is gone before the delete")
	}

	err = store.Delete(t.Context(), operatorID)
	if err != nil {
		t.Errorf("Delete: %v", err)
	}

	if operators.cores[operatorID] != nil {
		t.Error("the core of the deleted operator is still there")
	}
}
