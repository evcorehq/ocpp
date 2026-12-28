# gen

```go
import "github.com/evcorehq/ocpp/postgres/gen"
```

Package gen holds the Go code that sqlc generates from the SQL of the engine:
one method of [Queries] for each query in postgres/queries, with a struct for
its arguments and one for its rows.

Use package postgres and not this one. It implements the store ports with these
queries, in the right transactions, and turns their rows into the types of the
engine. The names and types here follow the tables and can change with every
migration.

Do not edit the other files of this package. Change the query, run sqlc with the
command in sqlc.yaml, and commit the result.

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp/postgres/gen).
This package is part of [`ocpp`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Queries]: https://pkg.go.dev/github.com/evcorehq/ocpp/postgres/gen#Queries
