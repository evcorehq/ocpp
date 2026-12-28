# migrate

```go
import "github.com/evcorehq/ocpp/internal/migrate"
```

Only this module can import this package.

Package migrate runs embedded SQL migrations on PostgreSQL with golang-migrate
([ADR
0031](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0031-golang-migrate.md)).

The core runs the migrations of every piece it composes when it starts ([ADR
0020](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0020-sqlc-and-migrations.md)).
Each piece numbers its own files from 1, so each has its own version table.

## Reference

| Name | What it is |
| --- | --- |
| [`Up`](https://pkg.go.dev/github.com/evcorehq/ocpp/internal/migrate#Up) | Up applies the missing migrations at the root of files, in version order. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp/internal/migrate).
This package is part of [`ocpp`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
