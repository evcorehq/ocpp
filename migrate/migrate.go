// Package migrate applies plain SQL migrations to PostgreSQL on start.
//
// The core runs the migrations of every piece it composes when it starts
// (docs/adr/0020). All tables live in one PostgreSQL schema, the first
// one in the search path of the connection, normally public, with plain
// names (docs/adr/0027). Each piece ships its migrations as a [Source]: a
// name and a file system that holds one file per migration.
//
// A migration file is named NNNN_name.up.sql: a version number of four or
// more digits, an underscore, a short name in lower case and the suffix
// .up.sql. Versions start at 1 and have no gap. A migration never changes
// once released: a change is a new migration.
//
// [Run] records each applied migration, by source, version and name, in
// the table schema_migration. It applies
// the missing ones in order, each in its own transaction. It refuses to
// run when a recorded name differs from the file's name. It holds a
// PostgreSQL advisory lock for the whole run, so two core instances that
// start at once never migrate together.
//
// The package uses database/sql only. The caller opens the database with
// the driver of its choice.
package migrate

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// firstVersion is the version of the first migration of a source.
const firstVersion = 1

// The groups of fileName: the version and the name.
const (
	versionGroup = 1
	nameGroup    = 2
)

// readRecordFailed is the error text when the record cannot be read.
const readRecordFailed = "migrate %s: read record: %w"

// lockKey is the key of the PostgreSQL advisory lock that Run holds.
// It is the ASCII text "ocppmigr" read as a 64-bit integer.
const lockKey int64 = 0x6f6370706d696772

var (
	fileName   = regexp.MustCompile(`^(\d{4,})_([a-z0-9_]+)\.up\.sql$`)
	sourceName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
)

// ErrInvalidSource reports a source that Run cannot apply: a name that is
// not a lower case identifier, a file whose name does
// not follow NNNN_name.up.sql, or versions with a gap or a repeat.
var ErrInvalidSource = errors.New("invalid migration source")

// ErrChangedMigration reports that the name recorded for a version in the
// database differs from the file name in the source. A released migration
// was renamed or replaced.
var ErrChangedMigration = errors.New("migration changed after it was applied")

// ErrUnknownVersion reports that the database holds a migration version
// the source does not have. The database is newer than the program.
var ErrUnknownVersion = errors.New("database has an unknown migration")

// Source is the set of migrations of one piece.
type Source struct {
	// FS holds the migration files at its root. Other files are ignored.
	FS fs.FS
	// Name identifies the piece in the record table schema_migration, for
	// example "ocppcore". It is a lower case identifier.
	Name string
}

// Migration is one migration file.
type Migration struct {
	// Name is the part of the file name after the version.
	Name string
	// SQL is the content of the file.
	SQL string
	// Version is the number at the start of the file name.
	Version int
}

// Read returns the migrations of src in version order. It returns an error
// that wraps ErrInvalidSource when the name, a file name or the
// sequence of versions is wrong.
func Read(src Source) ([]Migration, error) {
	if !sourceName.MatchString(src.Name) {
		return nil, fmt.Errorf(
			"%w: name %q is not a lower case identifier",
			ErrInvalidSource, src.Name,
		)
	}

	migrations, err := readFiles(src)
	if err != nil {
		return nil, err
	}

	slices.SortFunc(migrations, func(a, b Migration) int {
		return cmp.Compare(a.Version, b.Version)
	})

	for index, migration := range migrations {
		want := index + firstVersion
		if migration.Version != want {
			return nil, fmt.Errorf(
				"%w: %s: version %d found where %d was expected",
				ErrInvalidSource, src.Name, migration.Version, want,
			)
		}
	}

	return migrations, nil
}

// readFiles reads every .sql file at the root of src.FS, in no order.
func readFiles(src Source) ([]Migration, error) {
	entries, err := fs.ReadDir(src.FS, ".")
	if err != nil {
		return nil, fmt.Errorf("read migrations of %s: %w", src.Name, err)
	}

	migrations := []Migration{}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}

		migration, err := readFile(src, entry.Name())
		if err != nil {
			return nil, err
		}

		migrations = append(migrations, migration)
	}

	return migrations, nil
}

func readFile(src Source, name string) (Migration, error) {
	parts := fileName.FindStringSubmatch(name)
	if parts == nil {
		return Migration{}, fmt.Errorf(
			"%w: %s: file %q is not named NNNN_name.up.sql",
			ErrInvalidSource, src.Name, name,
		)
	}

	version, err := strconv.Atoi(parts[versionGroup])
	if err != nil {
		return Migration{}, fmt.Errorf(
			"%w: %s: file %q: %w", ErrInvalidSource, src.Name, name, err,
		)
	}

	content, err := fs.ReadFile(src.FS, name)
	if err != nil {
		return Migration{}, fmt.Errorf(
			"read migration %s/%s: %w", src.Name, name, err,
		)
	}

	return Migration{
		Name:    parts[nameGroup],
		SQL:     string(content),
		Version: version,
	}, nil
}

// Run applies the missing migrations of each source, in the order given.
// It reads every source first, so a wrong source changes nothing.
func Run(ctx context.Context, database *sql.DB, sources ...Source) error {
	plans := make([][]Migration, len(sources))

	for index, src := range sources {
		migrations, err := Read(src)
		if err != nil {
			return err
		}

		plans[index] = migrations
	}

	conn, err := database.Conn(ctx)
	if err != nil {
		return fmt.Errorf("migrate: connect: %w", err)
	}
	defer conn.Close() //nolint:errcheck // nothing to do on close failure

	_, err = conn.ExecContext(ctx, "SELECT pg_advisory_lock($1)", lockKey)
	if err != nil {
		return fmt.Errorf("migrate: take lock: %w", err)
	}

	err = apply(ctx, conn, sources, plans)

	_, unlockErr := conn.ExecContext(
		context.WithoutCancel(ctx), "SELECT pg_advisory_unlock($1)", lockKey,
	)
	if unlockErr != nil {
		unlockErr = fmt.Errorf("migrate: release lock: %w", unlockErr)
	}

	return errors.Join(err, unlockErr)
}

func apply(
	ctx context.Context,
	conn *sql.Conn,
	sources []Source,
	plans [][]Migration,
) error {
	for index, src := range sources {
		err := applySource(ctx, conn, src.Name, plans[index])
		if err != nil {
			return err
		}
	}

	return nil
}

func applySource(
	ctx context.Context,
	conn *sql.Conn,
	source string,
	migrations []Migration,
) error {
	err := prepareRecord(ctx, conn, source)
	if err != nil {
		return err
	}

	applied, err := appliedMigrations(ctx, conn, source)
	if err != nil {
		return err
	}

	err = checkKnown(source, applied, migrations)
	if err != nil {
		return err
	}

	return applyPending(ctx, conn, source, migrations, applied)
}

// applyPending applies, in order, each migration that is not applied yet.
func applyPending(
	ctx context.Context,
	conn *sql.Conn,
	source string,
	migrations []Migration,
	applied map[int]string,
) error {
	for _, migration := range migrations {
		_, done := applied[migration.Version]
		if done {
			continue
		}

		err := applyOne(ctx, conn, source, migration)
		if err != nil {
			return err
		}
	}

	return nil
}

// checkKnown returns an error that wraps ErrUnknownVersion when the
// database holds a version that the source does not have, and one that
// wraps ErrChangedMigration when a recorded name differs from the file's.
func checkKnown(
	source string,
	applied map[int]string,
	migrations []Migration,
) error {
	for version, name := range applied {
		if version < firstVersion || version > len(migrations) {
			return fmt.Errorf(
				"migrate %s: version %d: %w",
				source, version, ErrUnknownVersion,
			)
		}

		file := migrations[version-firstVersion].Name
		if file != name {
			return fmt.Errorf(
				"migrate %s: version %d is %q in the database, %q in the "+
					"source: %w",
				source, version, name, file, ErrChangedMigration,
			)
		}
	}

	return nil
}

// recordTable is the table that records the applied migrations of every
// source.
const recordTable = "schema_migration"

// prepareRecord creates the record table.
func prepareRecord(ctx context.Context, conn *sql.Conn, source string) error {
	_, err := conn.ExecContext(ctx,
		"CREATE TABLE IF NOT EXISTS "+recordTable+" ("+
			"source text NOT NULL, "+
			"version integer NOT NULL, "+
			"name text NOT NULL, "+
			"applied_at timestamptz NOT NULL DEFAULT now(), "+
			"PRIMARY KEY (source, version))",
	)
	if err != nil {
		return fmt.Errorf("migrate %s: prepare record: %w", source, err)
	}

	return nil
}

// appliedMigrations returns the name of each recorded version.
func appliedMigrations(
	ctx context.Context,
	conn *sql.Conn,
	source string,
) (map[int]string, error) {
	rows, err := conn.QueryContext(ctx,
		"SELECT version, name FROM "+recordTable+" WHERE source = $1", source,
	)
	if err != nil {
		return nil, fmt.Errorf(readRecordFailed, source, err)
	}
	defer rows.Close() //nolint:errcheck // rows.Err reports read failures

	applied := map[int]string{}

	for rows.Next() {
		var (
			version int
			name    string
		)

		err := rows.Scan(&version, &name)
		if err != nil {
			return nil, fmt.Errorf(readRecordFailed, source, err)
		}

		applied[version] = name
	}

	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf(readRecordFailed, source, err)
	}

	return applied, nil
}

func applyOne(
	ctx context.Context,
	conn *sql.Conn,
	source string,
	migration Migration,
) error {
	label := fmt.Sprintf(
		"%s %04d_%s", source, migration.Version, migration.Name,
	)

	transaction, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("migrate %s: begin: %w", label, err)
	}

	_, err = transaction.ExecContext(ctx, migration.SQL)
	if err == nil {
		_, err = transaction.ExecContext(ctx,
			"INSERT INTO "+recordTable+
				" (source, version, name) VALUES ($1, $2, $3)",
			source, migration.Version, migration.Name,
		)
	}

	if err != nil {
		return errors.Join(
			fmt.Errorf("migrate %s: %w", label, err),
			rollback(transaction),
		)
	}

	err = transaction.Commit()
	if err != nil {
		return fmt.Errorf("migrate %s: commit: %w", label, err)
	}

	return nil
}

func rollback(transaction *sql.Tx) error {
	err := transaction.Rollback()
	if err != nil {
		return fmt.Errorf("rollback: %w", err)
	}

	return nil
}
