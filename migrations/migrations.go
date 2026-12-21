// Package migrations holds the SQL migrations of the engine's tables.
//
// The core owns one data model for every OCPP version (docs/adr/0027):
// one PostgreSQL schema, plain table names, no version prefix. The core
// program runs these migrations on start, with package migrate.
package migrations

import (
	"context"
	"database/sql"
	"embed"
	"fmt"

	"github.com/evcorehq/ocpp/migrate"
)

// Name identifies the core's migrations in the record table.
const Name = "ocpp"

//go:embed *.up.sql
var files embed.FS

// Source returns the core's migrations, ready for migrate.Run.
func Source() migrate.Source {
	return migrate.Source{FS: files, Name: Name}
}

// Up applies the core's migrations to database, as the core program does on
// start. Integration tests migrate their template database with it.
func Up(ctx context.Context, database *sql.DB) error {
	err := migrate.Run(ctx, database, Source())
	if err != nil {
		return fmt.Errorf("%s migrations: %w", Name, err)
	}

	return nil
}
