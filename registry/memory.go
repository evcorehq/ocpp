package registry

import (
	"context"
	"fmt"
	"strings"
	"sync"
)

// key returns the registry key of an identity: the identity in lower
// case. See [Station.Identity].
func key(identity string) string {
	return strings.ToLower(identity)
}

// Memory is a [Store] in memory, for tests and for projects that embed
// the engine. The core program itself keeps no state in memory
// (docs/adr/0012): it uses the PostgreSQL store.
//
// The zero value is an empty registry, ready to use.
type Memory struct {
	stations map[string]Station
	mu       sync.RWMutex
}

var _ Store = (*Memory)(nil)

// Station returns the station with the given identity, compared without
// regard to case, or an error that wraps ErrUnknownStation.
func (m *Memory) Station(
	ctx context.Context,
	identity string,
) (Station, error) {
	err := ctx.Err()
	if err != nil {
		return Station{}, fmt.Errorf("registry: %w", err)
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	station, ok := m.stations[key(identity)]
	if !ok {
		return Station{}, fmt.Errorf(
			"registry: %q: %w", identity, ErrUnknownStation,
		)
	}

	return station, nil
}

// Save adds the station, or replaces the station with the same identity,
// compared without regard to case.
func (m *Memory) Save(ctx context.Context, station Station) error {
	err := ctx.Err()
	if err != nil {
		return fmt.Errorf("registry: %w", err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.stations == nil {
		m.stations = make(map[string]Station)
	}

	m.stations[key(station.Identity)] = station

	return nil
}
