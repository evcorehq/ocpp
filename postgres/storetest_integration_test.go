//go:build !unit && !functional

package postgres_test

import (
	"testing"

	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/ocpp/postgres"
	dispatch16 "github.com/evcorehq/ocpp16/dispatch"
	store201port "github.com/evcorehq/ocpp201/store"
	store21port "github.com/evcorehq/ocpp21/store"
	"github.com/evcorehq/ocppcore"
	"github.com/evcorehq/ocppcore/registry"
	"github.com/evcorehq/ocppcore/storetest"
	"github.com/evcorehq/testkit/testdb"
)

// The stores of the core keep the rules of ocppcore.
func TestStores(t *testing.T) {
	t.Parallel()

	t.Run("Stations", func(t *testing.T) {
		t.Parallel()
		storetest.Stations(t, func(t *testing.T) registry.Store {
			t.Helper()

			return postgres.NewStations(testdb.Pool(t), operator.DefaultID)
		})
	})
	t.Run("Sessions", func(t *testing.T) {
		t.Parallel()
		storetest.Sessions(t, func(t *testing.T) ocppcore.SessionStore {
			t.Helper()

			return postgres.NewSessions(testdb.Pool(t), operator.DefaultID)
		})
	})
	t.Run("Store16", func(t *testing.T) {
		t.Parallel()
		storetest.Store16(t, func(t *testing.T) dispatch16.Store {
			t.Helper()

			return postgres.NewStore16(testdb.Pool(t), operator.DefaultID)
		})
	})
	t.Run("Store201", func(t *testing.T) {
		t.Parallel()
		storetest.Store201(t, func(t *testing.T) store201port.Store {
			t.Helper()

			return postgres.NewStore201(testdb.Pool(t), operator.DefaultID)
		})
	})
	t.Run("Store21", func(t *testing.T) {
		t.Parallel()
		storetest.Store21(t, func(t *testing.T) store21port.Store {
			t.Helper()

			return postgres.NewStore21(testdb.Pool(t), operator.DefaultID)
		})
	})
}
