//go:build !unit && !functional

package migrations

import (
	"context"
	"database/sql"
	"io/fs"
	"testing"
	"testing/fstest"
	"time"

	"github.com/evcorehq/ocpp/internal/migrate"
	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/testkit/testdb"
)

// rowsBeforeOperators is a row in each table of an engine before the
// migration 0009_operator.
const rowsBeforeOperators = `
	INSERT INTO station (identity_key, identity, security_profile)
		VALUES ('cs001', 'CS001', 0);
	INSERT INTO station_connection
		VALUES ('cs001', 'CS001', 'c', 'g', 'ocpp1.6', true);
	INSERT INTO station_session VALUES
		('cs001', 'CS001', 'c', '', now(), 0, 'null', '[]', '[]');
	INSERT INTO station_message_id VALUES ('cs001', 'c', 1, 'm');
	INSERT INTO station_state
		VALUES ('cs001', 'CS001', 'ocpp1.6', 'Accepted', '{}');
	INSERT INTO connector_status
		VALUES ('cs001', 'ocpp1.6', 1, '{}', now());
	INSERT INTO connector_meter_value VALUES ('cs001', 'ocpp1.6', 1, '{}');
	INSERT INTO transaction
		VALUES ('cs001', 'CS001', 'ocpp1.6', '1', '{}', '{}', 'null');
	INSERT INTO transaction_meter_value
		VALUES ('cs001', 'ocpp1.6', '1', 0, '{}');
	INSERT INTO event (subprotocol, payload, identity_key, source)
		VALUES ('ocpp1.6', '', 'cs001', 'c/1');`

// The stations and the history from before the operators belong to the default
// operator (docs/adr/0040).
func TestUp_GivesOldRowsToTheDefaultOperator(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	database := databaseBefore(t, "0009")

	execute(ctx, t, database, rowsBeforeOperators)

	err := Up(ctx, database)
	if err != nil {
		t.Fatalf("Up: %v", err)
	}

	for _, table := range []string{
		"station", "station_connection", "station_session",
		"station_message_id", "station_state", "connector_status",
		"connector_meter_value", "transaction", "transaction_meter_value",
		"event",
	} {
		var owner string

		err := database.QueryRowContext(
			ctx, "SELECT operator_id FROM "+table,
		).Scan(&owner)
		if err != nil || owner != operator.DefaultID {
			t.Errorf("%s: operator %q, %v", table, owner, err)
		}
	}
}

// databaseBefore returns a database with the migrations before version.
func databaseBefore(t *testing.T, version string) *sql.DB {
	t.Helper()

	ctx, database := t.Context(), testdb.Pool(t)

	execute(ctx, t, database, "DROP SCHEMA public CASCADE")
	execute(ctx, t, database, "CREATE SCHEMA public")

	err := migrate.Up(ctx, database, Name, filesBefore(t, version))
	if err != nil {
		t.Fatalf("the migrations before %s: %v", version, err)
	}

	return database
}

// filesBefore returns the migrations before the given version.
func filesBefore(t *testing.T, version string) fs.FS {
	t.Helper()

	names, err := fs.Glob(files, "*")
	if err != nil {
		t.Fatalf("Glob: %v", err)
	}

	before := fstest.MapFS{}

	for _, name := range names {
		if name >= version {
			continue
		}

		data, err := files.ReadFile(name)
		if err != nil {
			t.Fatalf("ReadFile: %v", err)
		}

		before[name] = &fstest.MapFile{
			Data: data, Mode: fs.ModePerm, ModTime: time.Time{}, Sys: nil,
		}
	}

	return before
}

func execute(
	ctx context.Context, t *testing.T, database *sql.DB, statement string,
) {
	t.Helper()

	_, err := database.ExecContext(ctx, statement)
	if err != nil {
		t.Fatalf("%s: %v", statement, err)
	}
}
