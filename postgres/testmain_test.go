package postgres_test

import (
	"os"
	"testing"

	"github.com/evcorehq/ocpp/migrations"
	"github.com/evcorehq/testkit/testdb"
)

// TestMain starts PostgreSQL 19 for the integration tests and migrates
// their template database with the core's migrations.
func TestMain(m *testing.M) { os.Exit(testdb.Run(m, migrations.Up)) }
