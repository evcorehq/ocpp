//go:build !unit && !functional

package migrations

import (
	"testing"
)

// The source of an event holds a hash that gives the idTag back, so the events
// of the stations deleted before 0014 lose theirs too.
func TestUp_ForgetsTheSourceOfDeletedStations(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	database := databaseBefore(t, "0014")

	execute(ctx, t, database, `
		INSERT INTO event (operator_id, identity_key, subprotocol, source,
			payload)
		SELECT operator_id, identity, 'ocpp1.6', source, ''
		FROM operator, (VALUES ('deleted-abc', 'gone'), ('deleted-1', 'kept'))
			AS station (identity, source)`)
	execute(ctx, t, database, `
		INSERT INTO station (operator_id, identity_key, identity, deleted_at)
		SELECT operator_id, lower(identity), identity, deleted_at
		FROM operator, (VALUES ('deleted-abc', now()), ('deleted-1', NULL))
			AS station (identity, deleted_at)`)

	err := Up(ctx, database)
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
