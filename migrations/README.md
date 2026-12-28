# migrations

```go
import "github.com/evcorehq/ocpp/migrations"
```

Package migrations holds the SQL migrations of the engine's tables.

The core owns one data model for every OCPP version ([ADR
0027](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0027-shared-data-model.md)):
one PostgreSQL schema, plain table names, no version prefix. The core program
runs these migrations on start with [Up].

A file is named NNNN_name.up.sql. Versions start at 0001 and have no gap. A
released file never changes: a change is a new file.

## Example

Make the tables, or bring them up to date. A second call changes nothing. This
example has no output, because it needs a database.

```go
database, err := sql.Open("pgx", "postgres://ocpp@localhost:5432/ocpp")
if err != nil {
    fmt.Println(err)

    return
}

defer func() { _ = database.Close() }()

err = migrations.Up(context.Background(), database)
if err != nil {
    fmt.Println(err)
}
```

## Reference

| Name | What it is |
| --- | --- |
| [`Up`](https://pkg.go.dev/github.com/evcorehq/ocpp/migrations#Up) | Up applies the core's migrations to database, as the core program does on start. |
| [`Name`](https://pkg.go.dev/github.com/evcorehq/ocpp/migrations#Name) | Name identifies the core's migrations. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp/migrations).
This package is part of [`ocpp`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Up]: https://pkg.go.dev/github.com/evcorehq/ocpp/migrations#Up
