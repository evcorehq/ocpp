// Package postgres implements the store ports of the core on PostgreSQL 19
// or later, so the core holds no state in memory and any core instance can
// serve any station (docs/adr/0012).
//
//   - [Stations] is the [registry.Store] on the table station.
//   - [Connections] is the [link.Routes] store on the table
//     station_connection.
//   - [Sessions] is the [ocppcore.SessionStore] on the tables
//     station_session and station_message_id.
//
// The tables are part of the shared data model of every OCPP version
// (docs/adr/0027). Package migrations creates them: run migrations.Up on the
// database first. Every store compares station identities without regard to
// case.
//
// All SQL is written by hand, in the queries directory. sqlc generates the
// Go code of package github.com/evcorehq/ocpp/postgres/gen from it
// (docs/adr/0020). The package uses database/sql only: the program picks the
// driver.
package postgres
