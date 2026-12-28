# migrations

```go
import "github.com/evcorehq/ocpp/migrations"
```

Package migrations holds the SQL migrations of the engine's tables.

The core owns one data model for every OCPP version (docs/adr/0027): one
PostgreSQL schema, plain table names, no version prefix. The core program runs
these migrations on start with [Up].

A file is named NNNN_name.up.sql. Versions start at 0001 and have no gap. A
released file never changes: a change is a new file.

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
