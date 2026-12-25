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

	"github.com/evcorehq/ocpp/internal/migrate"
	"github.com/evcorehq/testkit/testdb"
	gomigrate "github.com/golang-migrate/migrate/v4"
)

const (
	// runners is how many core instances start at once in the lock test.
	runners = 8
	// runs is how many times a test runs the migrations; every run after
	// the first must apply nothing.
	runs = 2
	// noRow and oneRow are row counts of the table thing.
	noRow  = 0
	oneRow = 1
	// first and latest are the versions of the two files.
	first  = 1
	latest = 2
	// pollInterval is the time between two looks at a running migration.
	pollInterval = 10 * time.Millisecond
	// regularFile is the mode of a plain file.
	regularFile fs.FileMode = 0

	source      = "test"
	createFile  = "0001_create.up.sql"
	insertFile  = "0002_insert.up.sql"
	createThing = "CREATE TABLE thing (id int)"
	insertThing = "INSERT INTO thing VALUES (1)"

	upFailed  = "Up: %v"
	wantState = "state %+v, want %+v"
)

func files(contents map[string]string) fstest.MapFS {
	fsys := fstest.MapFS{}
	for name, content := range contents {
		fsys[name] = &fstest.MapFile{
			Data:    []byte(content),
			Mode:    regularFile,
			ModTime: time.Time{},
			Sys:     nil,
		}
	}

	return fsys
}

func twoFiles() fstest.MapFS {
	return files(map[string]string{
		createFile: createThing,
		insertFile: insertThing,
	})
}

// state is what the test migrations left in a database.
type state struct {
	// things is the row count of the table thing.
	things int
	// version is the version recorded for the test source.
	version int
	// dirty reports that the migration to version failed.
	dirty bool
}

// applied is the state once both files are applied once.
func applied() state {
	return state{things: oneRow, version: latest, dirty: false}
}

func stateOf(t *testing.T, database *sql.DB) state {
	t.Helper()

	var got state

	err := database.QueryRowContext(context.Background(),
		"SELECT (SELECT count(*) FROM thing), version, dirty "+
			"FROM migration_test",
	).Scan(&got.things, &got.version, &got.dirty)
	if err != nil {
		t.Fatalf("read state: %v", err)
	}

	return got
}

// A second run applies nothing, and the caller's handle stays open.
func TestUp_AppliesOnce(t *testing.T) {
	t.Parallel()

	database := testdb.Pool(t)

	for range runs {
		err := migrate.Up(context.Background(), database, source, twoFiles())
		if err != nil {
			t.Fatalf(upFailed, err)
		}
	}

	if got := stateOf(t, database); got != applied() {
		t.Errorf(wantState, got, applied())
	}
}

// Two sources that both number from 1 do not hide each other's files.
func TestUp_SourcesHaveTheirOwnVersion(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	database := testdb.Pool(t)
	other := files(map[string]string{
		"0001_other.up.sql": "CREATE TABLE other (id int)",
	})

	err := errors.Join(
		migrate.Up(ctx, database, "other", other),
		migrate.Up(ctx, database, source, twoFiles()),
	)
	if err != nil {
		t.Fatalf(upFailed, err)
	}

	if got := stateOf(t, database); got != applied() {
		t.Errorf(wantState, got, applied())
	}
}

// A database that is newer than the program stops the start.
func TestUp_UnknownVersion(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	database := testdb.Pool(t)

	err := migrate.Up(ctx, database, source, twoFiles())
	if err != nil {
		t.Fatalf(upFailed, err)
	}

	older := files(map[string]string{createFile: createThing})

	err = migrate.Up(ctx, database, source, older)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Up: error %v, want fs.ErrNotExist", err)
	}
}

// PostgreSQL rolls back every statement of a failed file. The version
// stays dirty, and a corrected file is not tried without an operator.
func TestUp_FailedMigration(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	database := testdb.Pool(t)
	broken := files(map[string]string{
		createFile: createThing,
		insertFile: insertThing + "; SELECT no_such_column FROM thing",
	})

	err := migrate.Up(ctx, database, source, broken)
	if err == nil {
		t.Fatal("Up: no error, want the failure of 0002_insert")
	}

	want := state{things: noRow, version: latest, dirty: true}
	if got := stateOf(t, database); got != want {
		t.Errorf(wantState, got, want)
	}

	err = migrate.Up(ctx, database, source, twoFiles())

	_, isDirty := errors.AsType[gomigrate.ErrDirty](err)
	if !isDirty {
		t.Errorf("Up: error %v, want ErrDirty", err)
	}
}

// Core instances that start at once migrate one after the other, under the
// advisory lock: each migration is applied exactly once.
func TestUp_ConcurrentRunnersApplyOnce(t *testing.T) {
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

			errs <- migrate.Up(ctx, database, source, twoFiles())
		})
	}

	close(start)
	group.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Errorf(upFailed, err)
		}
	}

	if got := stateOf(t, database); got != applied() {
		t.Errorf(wantState, got, applied())
	}
}

// A context that ends during a migration stops the run after it: the next
// one is not applied, and the version is not dirty.
func TestUp_StopsBetweenMigrations(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	database := testdb.Pool(t)

	go func() {
		defer cancel()

		waitForSleep(ctx, database)
	}()

	slow := files(map[string]string{
		createFile: createThing + "; SELECT pg_sleep(2)",
		insertFile: insertThing,
	})

	err := migrate.Up(ctx, database, source, slow)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Up: error %v, want context.Canceled", err)
	}

	want := state{things: noRow, version: first, dirty: false}
	if got := stateOf(t, database); got != want {
		t.Errorf(wantState, got, want)
	}
}

// waitForSleep returns when a migration of database runs pg_sleep, or when
// ctx ends.
func waitForSleep(ctx context.Context, database *sql.DB) {
	for sleeping := false; !sleeping; {
		err := database.QueryRowContext(ctx, `SELECT EXISTS (
			SELECT FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event = 'PgSleep')`,
		).Scan(&sleeping)
		if err != nil {
			return
		}

		time.Sleep(pollInterval)
	}
}

func TestUp_ClosedDatabase(t *testing.T) {
	t.Parallel()

	database := testdb.Pool(t)
	_ = database.Close()

	err := migrate.Up(context.Background(), database, source, twoFiles())
	if err == nil {
		t.Error("Up: no error on a closed database")
	}
}
