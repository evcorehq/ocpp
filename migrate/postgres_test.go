//go:build postgres

package migrate_test

import (
	"context"
	"database/sql"
	"io/fs"
	"os"
	"testing"
	"testing/fstest"
	"time"

	"github.com/evcorehq/ocpp/migrate"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// runs is how many times the test runs the migrations; the second run
// must apply nothing.
const runs = 2

// wantThings is the row count after the insert migration.
const wantThings = 1

// regularFile is the mode of a plain file.
const regularFile fs.FileMode = 0

func sqlFile(content string) *fstest.MapFile {
	return &fstest.MapFile{
		Data:    []byte(content),
		Mode:    regularFile,
		ModTime: time.Time{},
		Sys:     nil,
	}
}

//nolint:paralleltest // It shares one database with the other packages.
func TestRun_PostgreSQL(t *testing.T) {
	ctx := context.Background()

	database, err := sql.Open("pgx", os.Getenv("OCPP_DATABASE_URL"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	t.Cleanup(func() {
		_, _ = database.ExecContext(
			ctx, "DROP TABLE IF EXISTS migrate_thing; "+
				"DELETE FROM schema_migration WHERE source = 'migratetest'",
		)
		_ = database.Close()
	})

	src := migrate.Source{
		FS: fstest.MapFS{
			"0001_create.up.sql": sqlFile(
				"CREATE TABLE migrate_thing (id int)",
			),
			"0002_insert.up.sql": sqlFile(
				"INSERT INTO migrate_thing VALUES (1)",
			),
		},
		Name: "migratetest",
	}

	// The second run must find nothing to apply.
	for range runs {
		err = migrate.Run(ctx, database, src)
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
	}

	var things, records int

	err = database.QueryRowContext(ctx,
		"SELECT (SELECT count(*) FROM migrate_thing), "+
			"(SELECT count(*) FROM schema_migration "+
			"WHERE source = 'migratetest')",
	).Scan(&things, &records)
	if err != nil {
		t.Fatalf("count: %v", err)
	}

	if things != wantThings || records != runs {
		t.Errorf("things %d, records %d; want 1 and 2", things, records)
	}
}
