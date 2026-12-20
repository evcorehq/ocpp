//go:build !unit && !integration

package migrate

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"testing"
	"testing/fstest"
	"time"
)

const (
	name         = "ocpp"
	firstFile    = "0001_a.up.sql"
	createTable  = "CREATE TABLE a (id int)"
	addColumn    = "ALTER TABLE a ADD b int"
	migrationLen = 2
	unlock       = "unlock"
	firstName    = "create_station"
	begin        = "BEGIN"
	decimal      = 10
	noVersion    = 0
	regularFile  = fs.FileMode(0)
)

func file(content string) *fstest.MapFile {
	return &fstest.MapFile{
		Data:    []byte(content),
		Mode:    regularFile,
		ModTime: time.Time{},
		Sys:     nil,
	}
}

func dir() *fstest.MapFile {
	return &fstest.MapFile{
		Data:    nil,
		Mode:    fs.ModeDir,
		ModTime: time.Time{},
		Sys:     nil,
	}
}

func twoMigrations() fstest.MapFS {
	return fstest.MapFS{
		"0001_create_station.up.sql": file(createTable),
		"0002_add_column.up.sql":     file(addColumn),
		"README.md":                  file("not a migration"),
		"queries":                    dir(),
	}
}

// record is a schema_migration row.
func record(version int64, name string) []driver.Value {
	return []driver.Value{version, name}
}

func source(files fs.FS) Source {
	return Source{FS: files, Name: name}
}

func lockStatement(verb string) string {
	return fmt.Sprintf(
		"SELECT pg_advisory_%s($1)[%s]",
		verb, strconv.FormatInt(lockKey, decimal),
	)
}

func TestRead_OrdersByVersion(t *testing.T) {
	t.Parallel()

	got, err := Read(source(twoMigrations()))
	if err != nil {
		t.Fatalf("Read: unexpected error %v", err)
	}

	want := []Migration{
		{Name: firstName, SQL: createTable, Version: firstVersion},
		{Name: "add_column", SQL: addColumn, Version: migrationLen},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Read = %+v, want %+v", got, want)
	}
}

func TestRead_Empty(t *testing.T) {
	t.Parallel()

	got, err := Read(source(fstest.MapFS{}))
	if err != nil || !slices.Equal(got, []Migration{}) {
		t.Errorf("Read = %v, %v; want no migration and no error", got, err)
	}
}

func TestRead_InvalidName(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"Ocpp", "a.b", "", "1ocpp"} {
		_, err := Read(Source{FS: fstest.MapFS{}, Name: name})
		if !errors.Is(err, ErrInvalidSource) {
			t.Errorf("Read(%q): error %v, want ErrInvalidSource", name, err)
		}
	}
}

func TestRead_InvalidFiles(t *testing.T) {
	t.Parallel()

	tests := map[string][]string{
		"file without version":    {"create.up.sql"},
		"file without up suffix":  {"0001_create.sql"},
		"gap in versions":         {firstFile, "0003_c.up.sql"},
		"repeated version":        {firstFile, "0001_b.up.sql"},
		"first version is not 1":  {"0002_a.up.sql"},
		"version out of int size": {"99999999999999999999_a.up.sql"},
	}

	for name, names := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := Read(source(emptyFiles(names...)))
			if !errors.Is(err, ErrInvalidSource) {
				t.Errorf("Read: error %v, want ErrInvalidSource", err)
			}
		})
	}
}

func emptyFiles(names ...string) fstest.MapFS {
	files := fstest.MapFS{}
	for _, name := range names {
		files[name] = file("")
	}

	return files
}

// failFS lists its files but fails to open them, or fails to list them.
type failFS struct {
	files   fstest.MapFS
	failDir bool
}

func (f failFS) Open(name string) (fs.File, error) {
	if name != "." || f.failDir {
		return nil, errFake
	}

	opened, err := f.files.Open(name)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", name, err)
	}

	return opened, nil
}

func TestRead_FileSystemErrors(t *testing.T) {
	t.Parallel()

	for _, failDir := range []bool{true, false} {
		files := failFS{
			files:   fstest.MapFS{firstFile: file("")},
			failDir: failDir,
		}

		_, err := Read(source(files))
		if !errors.Is(err, errFake) {
			t.Errorf("Read (failDir %v): error %v, want errFake", failDir, err)
		}
	}
}

func TestRun_AppliesMissingMigrations(t *testing.T) {
	t.Parallel()

	database := newFakeDB(record(firstVersion, firstName))

	err := Run(context.Background(), database.open(t), source(twoMigrations()))
	if err != nil {
		t.Fatalf("Run: unexpected error %v", err)
	}

	want := []string{
		lockStatement("lock"),
		"CREATE TABLE IF NOT EXISTS schema_migration (" +
			"source text NOT NULL, version integer NOT NULL, " +
			"name text NOT NULL, " +
			"applied_at timestamptz NOT NULL DEFAULT now(), " +
			"PRIMARY KEY (source, version))",
		"SELECT version, name FROM schema_migration WHERE source = $1",
		begin,
		addColumn,
		"INSERT INTO schema_migration (source, version, name) " +
			"VALUES ($1, $2, $3)[ocpp 2 add_column]",
		"COMMIT",
		lockStatement(unlock),
	}
	if got := database.statements(); !slices.Equal(got, want) {
		t.Errorf("statements:\n%q\nwant:\n%q", got, want)
	}
}

func TestRun_NothingToApply(t *testing.T) {
	t.Parallel()

	database := newFakeDB(
		record(migrationLen, "add_column"),
		record(firstVersion, firstName),
	)

	err := Run(context.Background(), database.open(t), source(twoMigrations()))
	if err != nil {
		t.Fatalf("Run: unexpected error %v", err)
	}

	if slices.Contains(database.statements(), begin) {
		t.Error("Run began a transaction with nothing to apply")
	}
}

func TestRun_InvalidSourceChangesNothing(t *testing.T) {
	t.Parallel()

	database := newFakeDB()
	bad := Source{FS: fstest.MapFS{}, Name: "Bad"}

	err := Run(
		context.Background(), database.open(t), source(twoMigrations()), bad,
	)
	if !errors.Is(err, ErrInvalidSource) {
		t.Fatalf("Run: error %v, want ErrInvalidSource", err)
	}

	if got := database.statements(); got != nil {
		t.Errorf("Run sent %q before checking every source", got)
	}
}

func TestRun_UnknownVersion(t *testing.T) {
	t.Parallel()

	for _, version := range []int64{migrationLen + firstVersion, noVersion} {
		database := newFakeDB(record(version, firstName))

		err := Run(
			context.Background(), database.open(t), source(twoMigrations()),
		)
		if !errors.Is(err, ErrUnknownVersion) {
			t.Errorf("Run (version %d): error %v, want ErrUnknownVersion",
				version, err)
		}

		got := database.statements()
		if !slices.Contains(got, lockStatement(unlock)) {
			t.Errorf("Run did not release the lock: %q", got)
		}
	}
}

func TestRun_ChangedMigration(t *testing.T) {
	t.Parallel()

	database := newFakeDB(record(firstVersion, "renamed"))

	err := Run(context.Background(), database.open(t), source(twoMigrations()))
	if !errors.Is(err, ErrChangedMigration) {
		t.Fatalf("Run: error %v, want ErrChangedMigration", err)
	}

	if slices.Contains(database.statements(), begin) {
		t.Error("Run applied a migration after a changed one")
	}
}

func TestRun_RollsBackAFailedMigration(t *testing.T) {
	t.Parallel()

	database := newFakeDB()
	database.failOn = createTable

	err := Run(context.Background(), database.open(t), source(twoMigrations()))
	if !errors.Is(err, errFake) {
		t.Fatalf("Run: error %v, want errFake", err)
	}

	got := database.statements()
	if !slices.Contains(got, "ROLLBACK") || slices.Contains(got, "COMMIT") {
		t.Errorf("statements %q: want ROLLBACK and no COMMIT", got)
	}
}

func TestRun_DatabaseErrors(t *testing.T) {
	t.Parallel()

	tests := map[string]func(db *fakeDB){
		"connect":       func(db *fakeDB) { db.failOpen = true },
		"lock":          func(db *fakeDB) { db.failOn = "pg_advisory_lock" },
		"unlock":        func(db *fakeDB) { db.failOn = "pg_advisory_unlock" },
		"create record": func(db *fakeDB) { db.failOn = "CREATE TABLE" },
		"query record":  func(db *fakeDB) { db.failOn = "SELECT version" },
		"migration":     func(db *fakeDB) { db.failOn = "ALTER TABLE" },
		"read rows":     func(db *fakeDB) { db.failRows = true },
		"scan row": func(db *fakeDB) {
			db.records = [][]driver.Value{{"not a number", firstName}}
		},
		"begin":         func(db *fakeDB) { db.failBegin = true },
		"insert record": func(db *fakeDB) { db.failOn = "INSERT INTO" },
		"commit":        func(db *fakeDB) { db.failCommit = true },
		"rollback": func(db *fakeDB) {
			db.failOn = "INSERT INTO"
			db.failRollback = true
		},
	}

	for name, setup := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			database := newFakeDB()
			setup(database)

			err := Run(
				context.Background(), database.open(t), source(twoMigrations()),
			)
			if err == nil {
				t.Error("Run: no error, want one")
			}
		})
	}
}
