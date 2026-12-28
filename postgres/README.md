# postgres

[![Go Reference](https://pkg.go.dev/badge/github.com/evcorehq/ocpp/postgres.svg)](https://pkg.go.dev/github.com/evcorehq/ocpp/postgres)

Package `postgres` keeps the state of the engine in PostgreSQL 19 or later. Each
type implements a port of another package, so no other package of the engine
contains SQL.

| Type | Port | Tables |
| --- | --- | --- |
| `Operators` | `operator.Store` | `operator` |
| `Stations` | `registry.Store` of ocppcore | `station` |
| `Sessions` | `ocppcore.SessionStore` | `station_session`, `station_message_id` |
| `Connections` | `link.Routes` | `station_connection` |
| `Nodes` | `link.Nodes` | `gateway_node` |
| `Store16`, `Store201`, `Store21` | The store of each version engine, and the `Reader` of its Data API | `station_state`, `transaction` and others |
| `EventLog16`, `EventLog201`, `EventLog21` | The `Log` of each Events API | `event` |

## Use it

```go
database, err := sql.Open("pgx", url)
err = migrations.Up(ctx, database)

stations := postgres.NewStations(database, operator.DefaultID)
```

The program picks the driver: this package uses only `database/sql`. Each store
except `Operators` and `Nodes` sees the rows of one operator.

## Change a query

1. Change the file in [`queries`](queries). Change the tables in
   [`migrations`](../migrations) only with a new file.
2. Generate the Go code of [`gen`](gen):

   ```sh
   go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1 generate
   ```

3. Use the new code in the store, and run `make test-integration`. It starts
   PostgreSQL in Docker.

## Files

A file name says which part and which version it holds: `transactions201.go` has
the transactions of OCPP 2.0.1. `anonymize.go` takes the personal data out of
the history of a deleted station ([ADR
0033](../docs/adr/0033-soft-delete-of-stations.md)). `database.go` runs the
transactions.

`storetest_integration_test.go` runs the checks of
[`storetest`](https://github.com/evcorehq/ocppcore/tree/main/storetest) on every
store. To put the engine on another database, start from those checks.

[Back to ocpp](../README.md)
