package registry

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
)

// Error formats of the package.
const (
	wrapRegistry = "registry: %w"
	wrapStation  = "registry: %q: %w"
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
		return Station{}, fmt.Errorf(wrapRegistry, err)
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	station, ok := m.stations[key(identity)]
	if !ok {
		return Station{}, fmt.Errorf(wrapStation, identity, ErrUnknownStation)
	}

	return station, nil
}

// Stations returns up to limit stations, ordered by identity in lower case,
// that come after the identity after.
func (m *Memory) Stations(
	ctx context.Context,
	after string,
	limit int,
) ([]Station, error) {
	err := ctx.Err()
	if err != nil {
		return nil, fmt.Errorf(wrapRegistry, err)
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	var found []Station

	for _, next := range slices.Sorted(maps.Keys(m.stations)) {
		if len(found) >= limit {
			break
		}

		if next > key(after) {
			found = append(found, m.stations[next])
		}
	}

	return found, nil
}

// Create adds the station, or returns an error that wraps ErrStationExists.
func (m *Memory) Create(ctx context.Context, station Station) error {
	return m.change(ctx, func() error {
		_, ok := m.stations[key(station.Identity)]
		if ok {
			return fmt.Errorf(
				wrapStation, station.Identity, ErrStationExists,
			)
		}

		if m.stations == nil {
			m.stations = make(map[string]Station)
		}

		m.stations[key(station.Identity)] = station

		return nil
	})
}

// Update stores what change returns for the station with the given identity,
// or returns an error that wraps ErrUnknownStation.
func (m *Memory) Update(
	ctx context.Context,
	identity string,
	change func(Station) Station,
) error {
	return m.change(ctx, func() error {
		station, ok := m.stations[key(identity)]
		if !ok {
			return fmt.Errorf(wrapStation, identity, ErrUnknownStation)
		}

		m.stations[key(identity)] = change(station)

		return nil
	})
}

// Delete removes the station, or returns an error that wraps
// ErrUnknownStation.
func (m *Memory) Delete(ctx context.Context, identity string) error {
	return m.change(ctx, func() error {
		_, ok := m.stations[key(identity)]
		if !ok {
			return fmt.Errorf(wrapStation, identity, ErrUnknownStation)
		}

		delete(m.stations, key(identity))

		return nil
	})
}

// change runs work while it holds the store, unless ctx has ended.
func (m *Memory) change(ctx context.Context, work func() error) error {
	err := ctx.Err()
	if err != nil {
		return fmt.Errorf(wrapRegistry, err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	return work()
}
