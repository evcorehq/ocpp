# fault

```go
import "github.com/evcorehq/ocpp/internal/fault"
```

Only this module can import this package.

Package fault keeps the text of an internal fault, such as the error of a
database, from the callers of the APIs. The program logs the text.

## Reference

| Name | What it is |
| --- | --- |
| [`Ended`](https://pkg.go.dev/github.com/evcorehq/ocpp/internal/fault#Ended) | Ended returns the status of err, which wraps an error of a context. |
| [`Is`](https://pkg.go.dev/github.com/evcorehq/ocpp/internal/fault#Is) | Is reports whether err hides its text from the caller. |
| [`New`](https://pkg.go.dev/github.com/evcorehq/ocpp/internal/fault#New) | New returns err with the status that the caller of an API gets instead: code and text. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp/internal/fault).
This package is part of [`ocpp`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
