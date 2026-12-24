// Package migrate runs embedded SQL migrations on PostgreSQL with
// golang-migrate (docs/adr/0031).
//
// The core runs the migrations of every piece it composes when it starts
// (docs/adr/0020). Each piece numbers its own files from 1, so each has
// its own version table.
package migrate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5/stdlib"
)

// lockTimeout is how long Up waits for another core that migrates. The
// default of golang-migrate, 15 seconds, is too short for a migration that
// rewrites a large table.
const lockTimeout = 5 * time.Minute

// The names golang-migrate shows in its errors.
const (
	sourceName = "iofs"
	driverName = "pgx5"
)

// errNotPgx reports a database opened with another driver than pgx.
var errNotPgx = errors.New("the database driver is not pgx")

// Up applies the missing migrations at the root of files, in version
// order. Each file is named NNNN_name.up.sql. The table migration_<name>
// holds the version of the last one applied.
//
// A PostgreSQL advisory lock lets one core migrate at a time. When ctx
// ends, Up finishes the migration in progress and then stops.
//
// PostgreSQL rolls a failed migration back, but its version stays marked
// as dirty: every later Up fails with [migrate.ErrDirty] until an operator
// has checked the database and forced the version (README, "Migrations").
func Up(
	ctx context.Context,
	database *sql.DB,
	name string,
	files fs.FS,
) error {
	err := migrateSource(ctx, database, name, files)
	if err != nil {
		return fmt.Errorf("%s migrations: %w", name, err)
	}

	return nil
}

func migrateSource(
	ctx context.Context,
	database *sql.DB,
	name string,
	files fs.FS,
) error {
	source, err := iofs.New(files, ".")
	if err != nil {
		return fmt.Errorf("read files: %w", err)
	}

	own, err := reopen(ctx, database)
	if err != nil {
		return errors.Join(err, source.Close())
	}

	driver, err := pgx.WithInstance(own, newConfig(name))
	if err != nil {
		return errors.Join(
			fmt.Errorf("open version table: %w", err),
			source.Close(), own.Close(),
		)
	}

	runner, err := migrate.NewWithInstance(
		sourceName, source, driverName, driver,
	)
	if err != nil {
		return errors.Join(err, source.Close(), driver.Close())
	}

	err = run(ctx, runner)
	sourceErr, databaseErr := runner.Close()

	return errors.Join(err, sourceErr, databaseErr)
}

// run applies the missing migrations and stops between two of them when
// ctx ends.
func run(ctx context.Context, runner *migrate.Migrate) error {
	runner.LockTimeout = lockTimeout

	// GracefulStop has room for one value, so the send never blocks.
	stop := context.AfterFunc(ctx, func() { runner.GracefulStop <- true })
	defer stop()

	err := runner.Up()
	if err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("apply: %w", err)
	}

	// A run that GracefulStop ended returns no error.
	err = ctx.Err()
	if err != nil {
		return fmt.Errorf("stopped: %w", err)
	}

	return nil
}

// newConfig returns the settings of the PostgreSQL driver of
// golang-migrate: the version table, and its own defaults for the rest.
func newConfig(name string) *pgx.Config {
	config := new(pgx.Config)
	config.MigrationsTable = "migration_" + name

	return config
}

// reopen opens a second handle with the connection settings of database.
// golang-migrate closes the handle it works on, and database belongs to
// the caller.
func reopen(ctx context.Context, database *sql.DB) (*sql.DB, error) {
	conn, err := database.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	defer conn.Close() //nolint:errcheck // it only goes back to the pool

	var own *sql.DB

	err = conn.Raw(func(driverConn any) error {
		pgxConn, isPgx := driverConn.(*stdlib.Conn)
		if !isPgx {
			return errNotPgx
		}

		own = stdlib.OpenDB(*pgxConn.Conn().Config())

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read connection settings: %w", err)
	}

	return own, nil
}
