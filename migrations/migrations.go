// Package migrations holds the SQL migrations of the core's own tables.
//
// The core keeps its tables in the PostgreSQL schema "ocpp"
// (docs/adr/0027, Proposal). The core program runs these migrations on
// start, with package migrate, before the migrations of the version
// engines.
package migrations

import (
	"embed"

	"github.com/evcorehq/ocpp/migrate"
)

// Schema is the PostgreSQL schema of the core's tables.
const Schema = "ocpp"

//go:embed *.up.sql
var files embed.FS

// Source returns the core's migrations, ready for migrate.Run.
func Source() migrate.Source {
	return migrate.Source{FS: files, Schema: Schema}
}
