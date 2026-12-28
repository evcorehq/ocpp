// Package postgres implements the store ports of the core on PostgreSQL 19
// or later, so the core holds no state in memory and any core instance can
// serve any station (docs/adr/0012).
//
//   - [Operators] is the [operator.Store] on the table operator.
//   - [Stations] is the [registry.Store] on the table station.
//   - [Connections] is the [link.Routes] store on the table
//     station_connection.
//   - [Sessions] is the [ocppcore.SessionStore] on the tables
//     station_session and station_message_id.
//   - [Store16], [Store201] and [Store21] are the store ports of the version
//     engines, for the stations, the transactions and their events. The Data
//     API of each version reads the same tables through them.
//   - [EventLog16], [EventLog201] and [EventLog21] are the logs of the Events
//     API of each version, on the table event.
//
// Every store but Operators works for one operator, whose id its constructor
// takes. It reads and writes only the rows of that operator, so two operators
// can use the same station identity (docs/adr/0040).
//
// The tables are part of the shared data model of every OCPP version
// (docs/adr/0027). Package migrations creates them: run migrations.Up on the
// database first. Every store compares station identities without regard to
// case. The store of a version reads and writes only the rows of that version:
// a row with the messages of another version is not there for it.
//
// # Getting started
//
// Open the database with the pgx driver, run the migrations, and give each
// store the id of the operator it works for:
//
//	database, err := sql.Open("pgx", os.Getenv("OCPP_DATABASE_URL"))
//	// ...
//	err = migrations.Up(ctx, database)
//	// ...
//	stations := postgres.NewStations(database, operatorID)
//	sessions := postgres.NewSessions(database, operatorID)
//	store := postgres.NewStore16(database, operatorID)
//
// The program cmd/ocpp joins every store this way.
//
// # The SQL
//
// All SQL is written by hand, in the queries directory. sqlc generates the
// Go code of package github.com/evcorehq/ocpp/postgres/gen from it
// (docs/adr/0020). The package uses database/sql only: the program picks the
// driver.
package postgres
