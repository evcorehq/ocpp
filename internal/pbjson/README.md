# pbjson

```go
import "github.com/evcorehq/ocpp/internal/pbjson"
```

Only this module can import this package.

Package pbjson converts the messages of the OCPP 2.0.1 and 2.1 APIs to the JSON
of the spec and back, with package specjson of ocppapi.

The package checks no rule of the spec. The caller checks the JSON with ocpp201j
or ocpp21j: after [ToJSON], and before [FromJSON].

## Reference

| Name | What it is |
| --- | --- |
| [`FromJSON`](https://pkg.go.dev/github.com/evcorehq/ocpp/internal/pbjson#FromJSON) | FromJSON sets the fields of message from the JSON of the spec. |
| [`ToJSON`](https://pkg.go.dev/github.com/evcorehq/ocpp/internal/pbjson#ToJSON) | ToJSON returns the message as the JSON of the spec. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp/internal/pbjson).
This package is part of [`ocpp`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[FromJSON]: https://pkg.go.dev/github.com/evcorehq/ocpp/internal/pbjson#FromJSON
[ToJSON]: https://pkg.go.dev/github.com/evcorehq/ocpp/internal/pbjson#ToJSON
