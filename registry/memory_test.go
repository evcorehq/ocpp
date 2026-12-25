//go:build !functional && !integration

package registry

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/evcorehq/ocppsecurity"
)

const (
	identity      = "CS001"
	otherCase     = "cs001"
	stationsCount = 16
	pageSize      = 2
)

func create(t *testing.T, store *Memory, identities ...string) {
	t.Helper()

	for _, each := range identities {
		err := store.Create(t.Context(), New(each))
		if err != nil {
			t.Fatalf("Create %q: %v", each, err)
		}
	}
}

func TestMemory_Create(t *testing.T) {
	t.Parallel()

	var store Memory

	create(t, &store, identity)

	got, err := store.Station(t.Context(), otherCase)
	if err != nil || !got.Equal(New(identity)) {
		t.Errorf("Station = %+v, %v; want %s", got, err, identity)
	}

	err = store.Create(t.Context(), New(otherCase))
	if !errors.Is(err, ErrStationExists) {
		t.Errorf("second Create: %v, want ErrStationExists", err)
	}
}

func TestMemory_Update(t *testing.T) {
	t.Parallel()

	var store Memory

	create(t, &store, identity)

	err := store.Update(t.Context(), otherCase, func(station Station) Station {
		return station.SetProfile(ocppsecurity.ProfileBasic)
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}

	got, err := store.Station(t.Context(), identity)
	if err != nil || got.SecurityProfile != ocppsecurity.ProfileBasic {
		t.Errorf("Station = %+v, %v; want profile 1", got, err)
	}
}

func TestMemory_Delete(t *testing.T) {
	t.Parallel()

	var store Memory

	create(t, &store, identity)

	err := store.Delete(t.Context(), otherCase)
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}

	_, err = store.Station(t.Context(), identity)
	if !errors.Is(err, ErrUnknownStation) {
		t.Errorf("Station: %v, want ErrUnknownStation", err)
	}
}

func names(stations []Station) []string {
	identities := make([]string, len(stations))
	for index, station := range stations {
		identities[index] = station.Identity
	}

	return identities
}

func TestMemory_Stations(t *testing.T) {
	t.Parallel()

	var store Memory

	create(t, &store, "b", "C", "a")

	first, err := store.Stations(t.Context(), "", pageSize)
	if err != nil || !slices.Equal(names(first), []string{"a", "b"}) {
		t.Errorf("first page = %+v, %v; want a and b", first, err)
	}

	second, err := store.Stations(t.Context(), "B", pageSize)
	if err != nil || !slices.Equal(names(second), []string{"C"}) {
		t.Errorf("second page = %+v, %v; want C", second, err)
	}
}

// methods calls every method of store for the station CS001, except Create.
func methods(ctx context.Context, store *Memory) map[string]error {
	_, stationErr := store.Station(ctx, identity)

	return map[string]error{
		"Station": stationErr,
		"Update": store.Update(ctx, identity,
			func(station Station) Station { return station }),
		"Delete": store.Delete(ctx, identity),
	}
}

func TestMemory_UnknownStation(t *testing.T) {
	t.Parallel()

	for name, err := range methods(t.Context(), new(Memory)) {
		if !errors.Is(err, ErrUnknownStation) {
			t.Errorf("%s: %v, want ErrUnknownStation", name, err)
		}
	}
}

func TestMemory_CanceledContext(t *testing.T) {
	t.Parallel()

	var store Memory

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	all := methods(ctx, &store)
	all["Create"] = store.Create(ctx, New(identity))
	_, all["Stations"] = store.Stations(ctx, "", pageSize)

	for name, err := range all {
		if !errors.Is(err, context.Canceled) {
			t.Errorf("%s: %v, want context.Canceled", name, err)
		}
	}
}

func createAndRead(t *testing.T, store *Memory, index int) {
	t.Helper()

	name := fmt.Sprintf("CS%03d", index)

	err := store.Create(t.Context(), New(name))
	if err != nil {
		t.Errorf("Create %s: %v", name, err)
	}

	_, err = store.Station(t.Context(), name)
	if err != nil {
		t.Errorf("Station %s: %v", name, err)
	}
}

func TestMemory_Concurrent(t *testing.T) {
	t.Parallel()

	var (
		store Memory
		group sync.WaitGroup
	)

	for index := range stationsCount {
		group.Go(func() { createAndRead(t, &store, index) })
	}

	group.Wait()
}
