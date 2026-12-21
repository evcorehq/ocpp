//go:build !unit && !functional

package migrate_test

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/evcorehq/ocpp/migrate"
	"github.com/evcorehq/testkit/testdb"
)

const (
	// runs is how many times a test runs the migrations; every run after
	// the first must apply nothing.
	runs = 2
	// runners is how many core instances start at once in the lock test.
	runners = 8
	// wantThings is the row count after the insert migration.
	wantThings = 1
	// noThings is the row count when the insert migration failed.
	noThings  = 0
	runFailed = "Run: %v"
	// regularFile is the mode of a plain file.
	regularFile fs.FileMode = 0
	// testSource is the source name of the test migrations.
	testSource  = "migratetest"
	createThing = "CREATE TABLE migrate_thing (id int)"
	insertThing = "INSERT INTO migrate_thing VALUES (1)"
	createFile  = "0001_create.up.sql"
	insertFile  = "0002_insert.up.sql"
)

func sqlFile(content string) *fstest.MapFile {
	return &fstest.MapFile{
		Data:    []byte(content),
		Mode:    regularFile,
		ModTime: time.Time{},
		Sys:     nil,
	}
}

func testMigrations(files map[string]string) migrate.Source {
	fsys := fstest.MapFS{}
	for name, content := range files {
		fsys[name] = sqlFile(content)
	}

	return migrate.Source{FS: fsys, Name: testSource}
}

func twoMigrations() migrate.Source {
	return testMigrations(map[string]string{
		createFile: createThing,
		insertFile: insertThing,
	})
}

// state is what the test migrations left in a database.
type state struct {
	// things is the row count of migrate_thing.
	things int
	// records is the record count of the test source.
	records int
}

// applied returns the state once both test migrations are applied.
func applied() state { return state{things: wantThings, records: runs} }

// wantState is the message when a database holds the wrong state.
const wantState = "state %+v, want %+v"

// stateOf returns the state of database.
func stateOf(t *testing.T, database *sql.DB) state {
	t.Helper()

	var got state

	err := database.QueryRowContext(context.Background(),
		"SELECT (SELECT count(*) FROM migrate_thing), "+
			"(SELECT count(*) FROM schema_migration WHERE source = $1)",
		testSource,
	).Scan(&got.things, &got.records)
	if err != nil {
		t.Fatalf("count: %v", err)
	}

	return got
}

func TestRun_AppliesOnceOnPostgreSQL(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	database := testdb.Pool(t)

	for range runs {
		err := migrate.Run(ctx, database, twoMigrations())
		if err != nil {
			t.Fatalf(runFailed, err)
		}
	}

	if got := stateOf(t, database); got != applied() {
		t.Errorf(wantState, got, applied())
	}
}

// The core's own migrations are applied to the template, and recorded.
func TestRun_CoreMigrationsRecorded(t *testing.T) {
	t.Parallel()

	var station int

	err := testdb.Pool(t).QueryRowContext(context.Background(),
		"SELECT count(*) FROM schema_migration "+
			"WHERE source = 'ocpp' AND name = 'station'",
	).Scan(&station)
	if err != nil || station != wantThings {
		t.Errorf("station migration recorded %d times (%v), want once",
			station, err)
	}
}

func TestRun_ChangedMigrationOnPostgreSQL(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	database := testdb.Pool(t)

	err := migrate.Run(ctx, database, twoMigrations())
	if err != nil {
		t.Fatalf(runFailed, err)
	}

	renamed := testMigrations(map[string]string{
		"0001_renamed.up.sql": createThing,
		insertFile:            insertThing,
	})

	err = migrate.Run(ctx, database, renamed)
	if !errors.Is(err, migrate.ErrChangedMigration) {
		t.Errorf("Run: error %v, want ErrChangedMigration", err)
	}
}

func TestRun_UnknownVersionOnPostgreSQL(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	database := testdb.Pool(t)

	err := migrate.Run(ctx, database, twoMigrations())
	if err != nil {
		t.Fatalf(runFailed, err)
	}

	older := testMigrations(map[string]string{createFile: createThing})

	err = migrate.Run(ctx, database, older)
	if !errors.Is(err, migrate.ErrUnknownVersion) {
		t.Errorf("Run: error %v, want ErrUnknownVersion", err)
	}
}

// A failing migration is rolled back with its record: the database keeps
// the migrations before it and nothing of the failed one.
func TestRun_FailedMigrationRolledBack(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	database := testdb.Pool(t)

	broken := testMigrations(map[string]string{
		createFile: createThing,
		insertFile: insertThing + "; SELECT no_such_column FROM migrate_thing",
	})

	err := migrate.Run(ctx, database, broken)
	if err == nil {
		t.Fatal("Run: no error, want the failure of 0002_insert")
	}

	want := state{things: noThings, records: wantThings}
	if got := stateOf(t, database); got != want {
		t.Errorf(wantState, got, want)
	}
}

// Core instances that start at once migrate one after the other, under the
// advisory lock: each migration is applied and recorded exactly once.
func TestRun_ConcurrentRunnersApplyOnce(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	database := testdb.Pool(t)

	var (
		group sync.WaitGroup
		start = make(chan struct{})
		errs  = make(chan error, runners)
	)

	for range runners {
		group.Go(func() {
			<-start

			errs <- migrate.Run(ctx, database, twoMigrations())
		})
	}

	close(start)
	group.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Errorf(runFailed, err)
		}
	}

	if got := stateOf(t, database); got != applied() {
		t.Errorf(wantState, got, applied())
	}
}
