// Package migrations holds the SQL migrations of the engine's tables.
//
// The core owns one data model for every OCPP version ([ADR 0027]): one
// PostgreSQL schema, plain table names, no version prefix. The core program
// runs these migrations on start with [Up].
//
// A file is named NNNN_name.up.sql. Versions start at 0001 and have no gap. A
// released file never changes: a change is a new file.
//
// [ADR 0027]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0027-shared-data-model.md
package migrations

import (
	"context"
	"database/sql"
	"embed"

	"github.com/evcorehq/ocpp/internal/migrate"
)

// Name identifies the core's migrations. Their version is in the table
// migration_ocpp.
const Name = "ocpp"

//go:embed *.sql
var files embed.FS

// Up applies the core's migrations to database, as the core program does on
// start. Integration tests migrate their template database with it.
func Up(ctx context.Context, database *sql.DB) error {
	//nolint:wrapcheck // the error names the migrations
	return migrate.Up(ctx, database, Name, files)
}
