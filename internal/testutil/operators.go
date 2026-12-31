// Package testutil holds test cases that several packages share.
//
// [OperatorStore] checks that a store of operators does what [operator.Store]
// says. The in-memory store of package operator and the PostgreSQL store of
// package postgres run the same cases, so both behave the same.
package testutil

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/evcorehq/ocpp/operator"
)

// The operators of the test cases.
const (
	firstSlug  operator.Slug = "acme"
	secondSlug operator.Slug = "energia-sur"
	address                  = "csms.example.com:9090"
	onePage                  = 2
	lastOnPage               = onePage - 1
	allOnPage                = 10
	noOperator               = "00000000-0000-4000-8000-000000000000"
)

// OperatorStore checks that store does what [operator.Store] says. store is
// new.
func OperatorStore(t *testing.T, store operator.Store) {
	t.Helper()

	wantDefault(t, store)

	ctx := t.Context()
	first := newOperator("ACME", firstSlug)
	second := newOperator("Energía Sur", secondSlug)
	second.DeciderAddress = address
	token, newToken := operator.HashToken("a"), operator.HashToken("b")

	check(t, store.Create(ctx, second, operator.HashToken("c")))
	check(t, store.Create(ctx, first, token))
	wantError(t, store.Create(
		ctx, newOperator("Other", firstSlug), operator.HashToken("d"),
	), operator.ErrSlugTaken)

	wantPages(t, store, first, second)

	renamed, err := store.Rename(ctx, first.ID, "ACME Charging")
	check(t, err)

	first.Name = "ACME Charging"
	want(t, renamed, first)

	changed, err := store.SetDecider(ctx, first.ID, address)
	check(t, err)

	first.DeciderAddress = address
	want(t, changed, first)

	wantFound(t, store, first, token)

	check(t, store.SetToken(ctx, first.ID, newToken))
	wantFound(t, store, first, newToken)

	_, err = store.ByToken(ctx, token)
	wantError(t, err, operator.ErrUnknown)

	check(t, store.Delete(ctx, first.ID))
	wantPages(t, store, second)

	_, err = store.ByToken(ctx, newToken)
	wantError(t, err, operator.ErrUnknown)

	wantUnknown(t, store)
}

// OperatorStoreFault checks that every method of store reports a fault that is
// no error of the caller. The store fails, or ctx has ended.
func OperatorStoreFault(
	ctx context.Context, t *testing.T, store operator.Store,
) {
	t.Helper()

	for name, call := range calls(ctx, store, noOperator) {
		err := call()
		if err == nil || errors.Is(err, operator.ErrUnknown) {
			t.Errorf("%s: %v, want a fault of the store", name, err)
		}
	}

	_, err := store.Operators(ctx, "", allOnPage)
	if err == nil {
		t.Error("Operators: no error")
	}

	err = store.Create(
		ctx, newOperator("ACME", firstSlug), operator.HashToken("a"),
	)
	if err == nil || errors.Is(err, operator.ErrSlugTaken) {
		t.Errorf("Create: %v, want a fault of the store", err)
	}
}

// calls returns every call for one operator, for an operator that does not
// exist.
//
//nolint:wrapcheck // the test cases check the errors of the store
func calls(
	ctx context.Context, store operator.Store, operatorID string,
) map[string]func() error {
	return map[string]func() error{
		"Operator": func() error {
			_, err := store.Operator(ctx, operatorID)

			return err
		},
		"BySlug": func() error {
			_, err := store.BySlug(ctx, operator.Slug(operatorID))

			return err
		},
		"ByToken": func() error {
			_, err := store.ByToken(ctx, operator.HashToken("none"))

			return err
		},
		"Rename": func() error {
			_, err := store.Rename(ctx, operatorID, "Nobody")

			return err
		},
		"SetDecider": func() error {
			_, err := store.SetDecider(ctx, operatorID, address)

			return err
		},
		"SetToken": func() error {
			return store.SetToken(ctx, operatorID, operator.HashToken("e"))
		},
		"Delete": func() error { return store.Delete(ctx, operatorID) },
	}
}

func newOperator(name string, slug operator.Slug) operator.Operator {
	return operator.Operator{
		ID: operator.NewID(), Name: name, Slug: slug, DeciderAddress: "",
	}
}

// wantDefault checks that a new store has the default operator, and that no
// token gives it yet.
func wantDefault(t *testing.T, store operator.Store) {
	t.Helper()

	found, err := store.BySlug(t.Context(), operator.DefaultSlug)
	check(t, err)
	want(t, found, operator.Default())

	_, err = store.ByToken(t.Context(), operator.HashToken(""))
	wantError(t, err, operator.ErrUnknown)
}

// wantPages checks that the store lists the default operator and others, in
// the order of their slugs.
func wantPages(
	t *testing.T, store operator.Store, others ...operator.Operator,
) {
	t.Helper()

	sorted := slices.Concat(others, []operator.Operator{operator.Default()})
	slices.SortFunc(sorted, func(a, b operator.Operator) int {
		return cmp.Compare(a.Slug, b.Slug)
	})

	first, err := store.Operators(t.Context(), "", onePage)
	check(t, err)

	if len(first) != onePage {
		t.Fatalf("%d operators on a page of %d", len(first), onePage)
	}

	rest, err := store.Operators(
		t.Context(), first[lastOnPage].Slug, allOnPage,
	)
	check(t, err)

	if !slices.Equal(append(first, rest...), sorted) {
		t.Errorf("operators = %+v, %+v; want %+v", first, rest, sorted)
	}
}

// wantFound checks each way to find an operator.
func wantFound(
	t *testing.T, store operator.Store,
	wanted operator.Operator, hash operator.TokenHash,
) {
	t.Helper()

	byID, err := store.Operator(t.Context(), wanted.ID)
	check(t, err)
	want(t, byID, wanted)

	bySlug, err := store.BySlug(t.Context(), wanted.Slug)
	check(t, err)
	want(t, bySlug, wanted)

	byToken, err := store.ByToken(t.Context(), hash)
	check(t, err)
	want(t, byToken, wanted)
}

// wantUnknown checks every call for an operator that does not exist.
func wantUnknown(t *testing.T, store operator.Store) {
	t.Helper()

	// PostgreSQL text refuses U+0000, so no operator has it in its id.
	for _, operatorID := range []string{noOperator, "a\x00b"} {
		for name, call := range calls(t.Context(), store, operatorID) {
			err := call()
			if !errors.Is(err, operator.ErrUnknown) {
				t.Errorf("%s(%q): %v, want ErrUnknown", name, operatorID, err)
			}
		}
	}
}

func want(t *testing.T, got, wanted operator.Operator) {
	t.Helper()

	if got != wanted {
		t.Errorf("operator = %+v, want %+v", got, wanted)
	}
}

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func wantError(t *testing.T, got, wanted error) {
	t.Helper()

	if !errors.Is(got, wanted) {
		t.Fatalf("error = %v, want %v", got, wanted)
	}
}
