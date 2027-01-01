//go:build !unit && !integration

package session_test

import (
	"context"
	"slices"
	"testing"
	"time"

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

// want checks the revisions of the changes.
func (w *watchedStations) want(t *testing.T, revisions []int64) {
	t.Helper()

	if !slices.Equal(w.changed, revisions) {
		t.Errorf("changes of the revisions %v, want %v", w.changed, revisions)
	}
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

	watched.want(t, []int64{opened.Revision, asked.Revision})
}

// queuedChange returns a fixture whose change of the password waits in the
// outbox, the changes of its station from then on, and its clock.
func queuedChange(t *testing.T) (fixture, *watchedStations, *lateClock) {
	t.Helper()

	fix, posted, clock := lateFixture(t)
	watched := &watchedStations{Memory: fix.stations, changed: nil}
	//nolint:exhaustruct_v5 // The version of the test, no Decider.
	*fix.rules = *engine.New(engine.Config{
		Stations: watched, Store16: memstore.New(),
	})

	for _, call := range []string{clearCall, keyCall} {
		fix.callAsync(t.Context(), t, call)
		fix.work(t, <-posted.bodies)
	}

	fix.wantChanges(t, oneChange)

	watched.changed = nil

	return fix, watched, clock
}

// The end of a late CALL belongs to the session that was saved without it.
func TestFromContext_lateCall(t *testing.T) {
	t.Parallel()

	fix, watched, clock := queuedChange(t)
	queued := fix.current(t)

	clock.move(time.Minute)
	fix.frame(t, heartbeat)
	fix.wantChanges(t, noChanges)

	// The Runner saves once without the late CALL, and ends its change. Then it
	// saves that the answer to the Heartbeat.req went out.
	watched.want(t, []int64{queued.Revision + oneSave})
}

// oneSave is how much a save adds to the revision of a session.
const oneSave = 1

// current returns the session of the station.
func (fix fixture) current(t *testing.T) ocppcore.Session {
	t.Helper()

	current, err := fix.store.Load(t.Context(), station)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	return current
}

// The end of a CALL that waits when the connection closes belongs to the
// session that was saved without it.
func TestFromContext_closedConnection(t *testing.T) {
	t.Parallel()

	fix, watched, _ := queuedChange(t)
	queued := fix.current(t)

	err := fix.runner.Closed(t.Context(), fix.conn)
	if err != nil {
		t.Fatalf(closedFailed, err)
	}

	fix.wantChanges(t, noChanges)

	watched.want(t, []int64{queued.Revision + oneSave})
}

// Without a Runner there is no session.
func TestFromContext_none(t *testing.T) {
	t.Parallel()

	if current, found := session.FromContext(t.Context()); found {
		t.Errorf("FromContext = %+v", current)
	}
}
