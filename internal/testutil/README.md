# testutil

```go
import "github.com/evcorehq/ocpp/internal/testutil"
```

Only this module can import this package.

Package testutil holds test cases that several packages share.

[OperatorStore] checks that a store of operators does what [operator.Store]
says. The in-memory store of package operator and the PostgreSQL store of
package postgres run the same cases, so both behave the same.

## Reference

| Name | What it is |
| --- | --- |
| [`OperatorStore`](https://pkg.go.dev/github.com/evcorehq/ocpp/internal/testutil#OperatorStore) | OperatorStore checks that store does what operator.Store says. |
| [`OperatorStoreFault`](https://pkg.go.dev/github.com/evcorehq/ocpp/internal/testutil#OperatorStoreFault) | OperatorStoreFault checks that every method of store reports a fault that is no error of the caller. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp/internal/testutil).
This package is part of [`ocpp`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[OperatorStore]: https://pkg.go.dev/github.com/evcorehq/ocpp/internal/testutil#OperatorStore
[operator.Store]: https://pkg.go.dev/github.com/evcorehq/ocpp/operator#Store
