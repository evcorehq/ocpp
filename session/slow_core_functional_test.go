//go:build !unit && !integration

package session_test

import (
	"context"
	"testing"

	"github.com/evcorehq/ocpp/session"
	memstore16 "github.com/evcorehq/ocpp16/memstore"
	memstore21 "github.com/evcorehq/ocpp21/memstore"
	"github.com/evcorehq/ocppcore/engine"
	"github.com/evcorehq/ocppcore/registry"
)

// slowStations is the registry of a slow core. Before its first Update another
// core runs, and then that Update fails, as with a fault of the database.
type slowStations struct {
	registry.Store

	before *func()
}

func (s slowStations) Update(
	ctx context.Context,
	identity string,
	change func(registry.Station) registry.Station,
) error {
	if before := *s.before; before != nil {
		*s.before = nil

		before()

		return errBroken
	}

	//nolint:wrapcheck // The test compares the error.
	return s.Store.Update(ctx, identity, change)
}

// Two cores take the same CALL, when the slow one lost its place in the queue.
// The fast one sends it. The slow one then fails to open the change. The
// station has the new password, so its change must stay open (A01.FR.03).
func TestWork_PasswordSentByOtherCore(t *testing.T) {
	t.Parallel()

	fix, posted, _ := lateFixture(t)
	fix.callAsync(t.Context(), t, keyCall)

	body := <-posted.bodies
	before := func() { fix.work(t, body) }

	//nolint:exhaustruct_v5 // The versions of the tests, no Decider.
	rules := engine.New(engine.Config{
		Stations: slowStations{Store: fix.stations, before: &before},
		Store16:  memstore16.New(), Store21: memstore21.New(),
	})
	config := noConfig()
	config.Exchange = posted
	config.Engine = func() *engine.Engine { return rules }
	config.Store, config.Sender = fix.store, fix.sent

	err := session.New(config).Work(t.Context(), station, body)
	if err != nil {
		t.Errorf("slow core: %v", err)
	}

	fix.sent.want(t, keyCall)
	fix.wantChanges(t, oneChange)
}
