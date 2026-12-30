//go:build !unit && !functional

package migrations

import (
	"testing"

	"github.com/evcorehq/ocpp/internal/migrate"
	"github.com/evcorehq/testkit/testdb"
)

// The source of an event holds a hash that gives the idTag back, so the events
// of the stations deleted before 0014 lose theirs too.
func TestUp_ForgetsTheSourceOfDeletedStations(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	database := testdb.Pool(t)

	execute(ctx, t, database, "DROP SCHEMA public CASCADE")
	execute(ctx, t, database, "CREATE SCHEMA public")

	err := migrate.Up(ctx, database, Name, filesBefore(t, "0014"))
	if err != nil {
		t.Fatalf("the migrations before 0014: %v", err)
	}

	execute(ctx, t, database, `
		INSERT INTO event (operator_id, identity_key, subprotocol, source,
			payload)
		VALUES ('o', 'deleted-abc', 'ocpp1.6', 'gone', ''),
			('o', 'cs001', 'ocpp1.6', 'kept', '')`)

	err = Up(ctx, database)
	if err != nil {
		t.Fatalf("Up: %v", err)
	}

	var sources string

	err = database.QueryRowContext(
		ctx, "SELECT string_agg(source, ' ') FROM event",
	).Scan(&sources)
	if err != nil || sources != "kept" {
		t.Errorf("sources = %q (%v), want kept", sources, err)
	}
}
