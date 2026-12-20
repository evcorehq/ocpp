//go:build !functional && !integration

package registry

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
)

const (
	ocpp16        = "ocpp1.6"
	saveFailed    = "Save: unexpected error %v"
	identity      = "CS001"
	stationsCount = 16
)

// Security profiles, by their number in the spec.
const (
	noProfile = iota
	unsecuredBasicAuth
	tlsBasicAuth
	tlsClientCertificate
)

func station(subprotocol string, profile int) Station {
	return Station{
		Identity:        identity,
		Subprotocol:     subprotocol,
		SecurityProfile: profile,
	}
}

func TestMemory_SaveAndStation(t *testing.T) {
	t.Parallel()

	var store Memory

	ctx := context.Background()
	want := station(ocpp16, tlsBasicAuth)

	err := store.Save(ctx, want)
	if err != nil {
		t.Fatalf(saveFailed, err)
	}

	got, err := store.Station(ctx, identity)
	if err != nil || got != want {
		t.Errorf("Station = %+v, %v; want %+v, nil", got, err, want)
	}
}

func TestMemory_SaveReplaces(t *testing.T) {
	t.Parallel()

	var store Memory

	ctx := context.Background()
	want := station("ocpp2.1", tlsClientCertificate)

	first := station(ocpp16, unsecuredBasicAuth)

	for _, saved := range []Station{first, want} {
		err := store.Save(ctx, saved)
		if err != nil {
			t.Fatalf(saveFailed, err)
		}
	}

	got, err := store.Station(ctx, identity)
	if err != nil || got != want {
		t.Errorf("Station = %+v, %v; want %+v, nil", got, err, want)
	}
}

func TestMemory_IdentityIgnoresCase(t *testing.T) {
	t.Parallel()

	var store Memory

	ctx := context.Background()
	want := station("ocpp2.0.1", tlsBasicAuth)
	want.Identity = "cs001"

	for _, saved := range []Station{station(ocpp16, noProfile), want} {
		err := store.Save(ctx, saved)
		if err != nil {
			t.Fatalf(saveFailed, err)
		}
	}

	got, err := store.Station(ctx, identity)
	if err != nil || got != want {
		t.Errorf("Station(%q) = %+v, %v; want %+v, nil",
			identity, got, err, want)
	}
}

func TestMemory_UnknownStation(t *testing.T) {
	t.Parallel()

	var store Memory

	_, err := store.Station(context.Background(), "CS404")
	if !errors.Is(err, ErrUnknownStation) {
		t.Errorf("Station: error %v, want ErrUnknownStation", err)
	}
}

func TestMemory_CanceledContext(t *testing.T) {
	t.Parallel()

	var store Memory

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := store.Save(ctx, station("", noProfile))
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Save: error %v, want context.Canceled", err)
	}

	_, err = store.Station(ctx, identity)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Station: error %v, want context.Canceled", err)
	}
}

func saveAndRead(t *testing.T, store *Memory, index int) {
	t.Helper()

	ctx := context.Background()
	saved := station("", noProfile)
	saved.Identity = fmt.Sprintf("CS%03d", index)

	err := store.Save(ctx, saved)
	if err != nil {
		t.Errorf("Save %s: %v", saved.Identity, err)
	}

	_, err = store.Station(ctx, saved.Identity)
	if err != nil {
		t.Errorf("Station %s: %v", saved.Identity, err)
	}
}

func TestMemory_Concurrent(t *testing.T) {
	t.Parallel()

	var (
		store Memory
		group sync.WaitGroup
	)

	for index := range stationsCount {
		group.Go(func() { saveAndRead(t, &store, index) })
	}

	group.Wait()
}
