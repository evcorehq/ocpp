//go:build !unit && !integration

package session_test

import (
	"context"
	"slices"
	"testing"

	"github.com/evcorehq/ocpp/session"
	"github.com/evcorehq/ocpp16/memstore"
	"github.com/evcorehq/ocppcore"
	"github.com/evcorehq/ocppcore/engine"
	"github.com/evcorehq/ocppcore/registry"
)

// watchedStations keeps the revisions of the sessions that its changes belong
// to.
type watchedStations struct {
	*registry.Memory

	changed []int64
}

func (w *watchedStations) Update(
	ctx context.Context,
	identity string,
	change func(registry.Station) registry.Station,
) error {
	current, _ := session.FromContext(ctx)
	w.changed = append(w.changed, current.Revision)

	//nolint:wrapcheck // The Memory names its faults.
	return w.Memory.Update(ctx, identity, change)
}

// A store sees to which session a save belongs: for a CALL of the CSMS, and for
// the answer of the station.
func TestFromContext(t *testing.T) {
	t.Parallel()

	fix := newFixture16(t)
	watched := &watchedStations{Memory: fix.stations, changed: nil}
	config := noConfig()
	config.Store, config.Sender = fix.store, fix.sent
	//nolint:exhaustruct_v5 // The version of the test, no Decider.
	rules := engine.New(engine.Config{
		Stations: watched, Store16: memstore.New(),
	})
	config.Engine = func() *engine.Engine { return rules }
	fix.runner = session.New(config)

	opened := fix.current(t)
	sent := fix.callAsync(t.Context(), t, keyCall)
	fix.sent.want(t, keyCall)

	asked := fix.current(t)
	fix.frame(t, keyResult)
	wantError(t, (<-sent).err, nil)

	want := []int64{opened.Revision, asked.Revision}
	if !slices.Equal(watched.changed, want) {
		t.Errorf("changes of the revisions %v, want %v", watched.changed, want)
	}
}

// current returns the session of the station.
func (fix fixture) current(t *testing.T) ocppcore.Session {
	t.Helper()

	current, err := fix.store.Load(t.Context(), station)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	return current
}

// Without a Runner there is no session.
func TestFromContext_none(t *testing.T) {
	t.Parallel()

	if current, found := session.FromContext(t.Context()); found {
		t.Errorf("FromContext = %+v", current)
	}
}
