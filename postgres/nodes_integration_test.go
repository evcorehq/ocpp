//go:build !unit && !functional

package postgres_test

import (
	"errors"
	"testing"
	"time"

	"github.com/evcorehq/ocpp/link"
	"github.com/evcorehq/ocpp/postgres"
	"github.com/evcorehq/testkit/testdb"
)

// The last heartbeat of a node counts, with the age by the clock of the
// database. Forget keeps a node that has sent a heartbeat since.
func TestNodes(t *testing.T) {
	t.Parallel()

	const (
		first   = 0
		noAge   = 0
		oneNode = 1
		staying = "gateway-a"
		leaving = "gateway-b"
		oldBoot = "0190a5c8-0000-7000-8000-000000000000"
		newBoot = "0190a5c8-0000-7000-8000-000000000001"
	)

	ctx := t.Context()
	store := postgres.NewNodes(testdb.Pool(t))

	err := errors.Join(
		store.Beat(ctx, staying, oldBoot),
		store.Beat(ctx, leaving, oldBoot),
		store.Beat(ctx, staying, newBoot),
		store.Forget(ctx, link.Node{
			ID: staying, BootID: oldBoot, Age: time.Hour,
		}),
		store.Forget(ctx, link.Node{
			ID: leaving, BootID: oldBoot, Age: noAge,
		}),
	)
	if err != nil {
		t.Fatal(err)
	}

	nodes, err := store.Nodes(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if len(nodes) != oneNode || nodes[first].ID != staying ||
		nodes[first].BootID != newBoot || nodes[first].Age > time.Minute {
		t.Errorf("nodes = %+v, want gateway-a with its new boot", nodes)
	}
}
