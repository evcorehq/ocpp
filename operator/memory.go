package operator

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"sync"
)

// Error formats of the package.
const (
	wrapStore    = "operator: %w"
	wrapOperator = "operator: %q: %w"
)

// Memory is a [Store] in memory, for tests and for projects that embed the
// engine. It knows no stations, so Delete never returns [ErrHasStations]. Use
// [NewMemory].
type Memory struct {
	operators map[string]Operator
	tokens    map[TokenHash]string
	mu        sync.RWMutex
}

var _ Store = (*Memory)(nil)

// NewMemory returns a store with the default operator, which has no API token
// yet.
func NewMemory() *Memory {
	return &Memory{
		operators: map[string]Operator{DefaultID: Default()},
		tokens:    map[TokenHash]string{},
		mu:        sync.RWMutex{},
	}
}

// Operator implements [Store].
func (m *Memory) Operator(
	ctx context.Context,
	operatorID string,
) (Operator, error) {
	return m.find(
		ctx,
		operatorID,
		func(found Operator) bool { return found.ID == operatorID },
	)
}

// BySlug implements [Store].
func (m *Memory) BySlug(ctx context.Context, slug Slug) (Operator, error) {
	return m.find(ctx, string(slug), func(found Operator) bool {
		return found.Slug == slug
	})
}

// ByToken implements [Store].
func (m *Memory) ByToken(
	ctx context.Context,
	hash TokenHash,
) (Operator, error) {
	return m.find(ctx, "", func(found Operator) bool {
		return m.tokens[hash] == found.ID
	})
}

// Operators implements [Store].
func (m *Memory) Operators(
	ctx context.Context,
	after Slug,
	limit int,
) ([]Operator, error) {
	err := ctx.Err()
	if err != nil {
		return nil, fmt.Errorf(wrapStore, err)
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	var found []Operator

	for _, next := range m.operators {
		if next.Slug > after {
			found = append(found, next)
		}
	}

	slices.SortFunc(found, func(a, b Operator) int {
		return cmp.Compare(a.Slug, b.Slug)
	})

	return found[:min(limit, len(found))], nil
}

// Create implements [Store].
func (m *Memory) Create(
	ctx context.Context,
	created Operator,
	hash TokenHash,
) error {
	err := ctx.Err()
	if err != nil {
		return fmt.Errorf(wrapStore, err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	for _, other := range m.operators {
		if other.Slug == created.Slug {
			return fmt.Errorf(wrapOperator, created.Slug, ErrSlugTaken)
		}
	}

	m.operators[created.ID] = created
	m.tokens[hash] = created.ID

	return nil
}

// Rename implements [Store].
func (m *Memory) Rename(
	ctx context.Context,
	operatorID, name string,
) (Operator, error) {
	return m.change(
		ctx,
		operatorID,
		func(changed *Operator) { changed.Name = name },
	)
}

// SetDecider implements [Store].
func (m *Memory) SetDecider(
	ctx context.Context,
	operatorID, address string,
) (Operator, error) {
	return m.change(ctx, operatorID, func(changed *Operator) {
		changed.DeciderAddress = address
	})
}

// SetToken implements [Store].
func (m *Memory) SetToken(
	ctx context.Context,
	operatorID string,
	hash TokenHash,
) error {
	_, err := m.change(ctx, operatorID, func(*Operator) {
		m.forgetToken(operatorID)
		m.tokens[hash] = operatorID
	})

	return err
}

// Delete implements [Store].
func (m *Memory) Delete(ctx context.Context, operatorID string) error {
	err := ctx.Err()
	if err != nil {
		return fmt.Errorf(wrapStore, err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.operators[operatorID]; !ok {
		return fmt.Errorf(wrapOperator, operatorID, ErrUnknown)
	}

	m.forgetToken(operatorID)
	delete(m.operators, operatorID)

	return nil
}

// find returns the operator that match accepts. name tells which one it is in
// the error.
func (m *Memory) find(
	ctx context.Context,
	name string,
	match func(Operator) bool,
) (Operator, error) {
	err := ctx.Err()
	if err != nil {
		return Operator{}, fmt.Errorf(wrapStore, err)
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, found := range m.operators {
		if match(found) {
			return found, nil
		}
	}

	return Operator{}, fmt.Errorf(wrapOperator, name, ErrUnknown)
}

// change applies work to the operator with the id and returns the result.
func (m *Memory) change(
	ctx context.Context,
	operatorID string,
	work func(*Operator),
) (Operator, error) {
	err := ctx.Err()
	if err != nil {
		return Operator{}, fmt.Errorf(wrapStore, err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	changed, ok := m.operators[operatorID]
	if !ok {
		return Operator{}, fmt.Errorf(wrapOperator, operatorID, ErrUnknown)
	}

	work(&changed)
	m.operators[operatorID] = changed

	return changed, nil
}

// forgetToken removes the token of the operator with the id.
func (m *Memory) forgetToken(operatorID string) {
	for hash, owner := range m.tokens {
		if owner == operatorID {
			delete(m.tokens, hash)
		}
	}
}
