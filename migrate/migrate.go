// Package migrate applies plain SQL migrations to PostgreSQL on start.
//
// The core runs the migrations of every piece it composes when it starts
// (docs/adr/0020). Each piece keeps its tables in its own PostgreSQL schema
// (docs/adr/0027, Proposal) and ships its migrations as a [Source]: the
// schema name and a file system that holds one file per migration.
//
// A migration file is named NNNN_name.up.sql: a version number of four or
// more digits, an underscore, a short name in lower case and the suffix
// .up.sql. Versions start at 1 and have no gap. A migration never changes
// once released: a change is a new migration.
//
// [Run] records each applied migration, by version and name, in the table
// schema_migration of the source's schema. It applies the missing ones in
// order, each in its own transaction with the source's schema first in the
// search path, so a migration file uses plain table names. It refuses to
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
	schemaName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
)

// ErrInvalidSource reports a source that Run cannot apply: a schema name
// that is not a lower case PostgreSQL identifier, a file whose name does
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
	// Schema is the PostgreSQL schema that holds the piece's tables and
	// its schema_migration record, for example "ocpp16".
	Schema string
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
// that wraps ErrInvalidSource when the schema name, a file name or the
// sequence of versions is wrong.
func Read(src Source) ([]Migration, error) {
	if !schemaName.MatchString(src.Schema) {
		return nil, fmt.Errorf(
			"%w: schema %q is not a lower case identifier",
			ErrInvalidSource, src.Schema,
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
				ErrInvalidSource, src.Schema, migration.Version, want,
			)
		}
	}

	return migrations, nil
}

// readFiles reads every .sql file at the root of src.FS, in no order.
func readFiles(src Source) ([]Migration, error) {
	entries, err := fs.ReadDir(src.FS, ".")
	if err != nil {
		return nil, fmt.Errorf("read migrations of %s: %w", src.Schema, err)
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
			ErrInvalidSource, src.Schema, name,
		)
	}

	version, err := strconv.Atoi(parts[versionGroup])
	if err != nil {
		return Migration{}, fmt.Errorf(
			"%w: %s: file %q: %w", ErrInvalidSource, src.Schema, name, err,
		)
	}

	content, err := fs.ReadFile(src.FS, name)
	if err != nil {
		return Migration{}, fmt.Errorf(
			"read migration %s/%s: %w", src.Schema, name, err,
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
		err := applySource(ctx, conn, src.Schema, plans[index])
		if err != nil {
			return err
		}
	}

	return nil
}

func applySource(
	ctx context.Context,
	conn *sql.Conn,
	schema string,
	migrations []Migration,
) error {
	err := prepareRecord(ctx, conn, schema)
	if err != nil {
		return err
	}

	applied, err := appliedMigrations(ctx, conn, schema)
	if err != nil {
		return err
	}

	err = checkKnown(schema, applied, migrations)
	if err != nil {
		return err
	}

	return applyPending(ctx, conn, schema, migrations, applied)
}

// applyPending applies, in order, each migration that is not applied yet.
func applyPending(
	ctx context.Context,
	conn *sql.Conn,
	schema string,
	migrations []Migration,
	applied map[int]string,
) error {
	for _, migration := range migrations {
		_, done := applied[migration.Version]
		if done {
			continue
		}

		err := applyOne(ctx, conn, schema, migration)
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
	schema string,
	applied map[int]string,
	migrations []Migration,
) error {
	for version, name := range applied {
		if version < firstVersion || version > len(migrations) {
			return fmt.Errorf(
				"migrate %s: version %d: %w",
				schema, version, ErrUnknownVersion,
			)
		}

		file := migrations[version-firstVersion].Name
		if file != name {
			return fmt.Errorf(
				"migrate %s: version %d is %q in the database, %q in the "+
					"source: %w",
				schema, version, name, file, ErrChangedMigration,
			)
		}
	}

	return nil
}

// prepareRecord creates the schema and its schema_migration table.
func prepareRecord(ctx context.Context, conn *sql.Conn, schema string) error {
	statements := []string{
		"CREATE SCHEMA IF NOT EXISTS " + schema,
		"CREATE TABLE IF NOT EXISTS " + schema + ".schema_migration (" +
			"version integer PRIMARY KEY, " +
			"name text NOT NULL, " +
			"applied_at timestamptz NOT NULL DEFAULT now())",
	}

	for _, statement := range statements {
		_, err := conn.ExecContext(ctx, statement)
		if err != nil {
			return fmt.Errorf("migrate %s: prepare record: %w", schema, err)
		}
	}

	return nil
}

// appliedMigrations returns the name of each recorded version.
func appliedMigrations(
	ctx context.Context,
	conn *sql.Conn,
	schema string,
) (map[int]string, error) {
	// Read checks the schema name, so it is a plain identifier.
	query := "SELECT version, name FROM " + //nolint:gosec // see above
		schema + ".schema_migration"

	rows, err := conn.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf(readRecordFailed, schema, err)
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
			return nil, fmt.Errorf(readRecordFailed, schema, err)
		}

		applied[version] = name
	}

	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf(readRecordFailed, schema, err)
	}

	return applied, nil
}

func applyOne(
	ctx context.Context,
	conn *sql.Conn,
	schema string,
	migration Migration,
) error {
	label := fmt.Sprintf(
		"%s %04d_%s", schema, migration.Version, migration.Name,
	)

	transaction, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("migrate %s: begin: %w", label, err)
	}

	// The migration runs with the source's schema first in the search
	// path, so its files use plain table names. Read checks the schema
	// name, so it is a plain identifier.
	_, err = transaction.ExecContext(
		ctx, "SET LOCAL search_path TO "+schema,
	)
	if err == nil {
		_, err = transaction.ExecContext(ctx, migration.SQL)
	}

	if err == nil {
		// Read checks the schema name, so it is a plain identifier.
		insert := "INSERT INTO " + //nolint:gosec // see the line above
			schema + ".schema_migration (version, name) VALUES ($1, $2)"

		_, err = transaction.ExecContext(
			ctx, insert, migration.Version, migration.Name,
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
