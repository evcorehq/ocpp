package migrations

import (
	"os"
	"testing"

	"github.com/evcorehq/testkit/testdb"
)

// TestMain starts PostgreSQL 19 for the integration tests and migrates
// their template database with Up.
func TestMain(m *testing.M) { os.Exit(testdb.Run(m, Up)) }
