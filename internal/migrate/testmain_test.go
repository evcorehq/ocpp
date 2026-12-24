package migrate_test

import (
	"os"
	"testing"

	"github.com/evcorehq/testkit/testdb"
)

// TestMain starts PostgreSQL 19 for the integration tests, with an empty
// template database.
func TestMain(m *testing.M) { os.Exit(testdb.Run(m, nil)) }
