// Package migrations holds the SQL migrations of the engine's tables.
//
// The core owns one data model for every OCPP version (docs/adr/0027):
// one PostgreSQL schema, plain table names, no version prefix. The core
// program runs these migrations on start, with package migrate.
package migrations

import (
	"embed"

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
