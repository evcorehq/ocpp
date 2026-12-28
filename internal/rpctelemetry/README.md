# rpctelemetry

```go
import "github.com/evcorehq/ocpp/internal/rpctelemetry"
```

Only this module can import this package.

Package rpctelemetry records gRPC calls with OpenTelemetry: a span and a
duration for each call ([ADR
0037](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0037-opentelemetry.md)).
The API server uses the server side, and the Decider client the client side.

No span holds the text of an error, which can carry data of a driver. A span
holds the request and the answer only when the operator asks for it, with the
secrets masked ([ADR
0038](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0038-payloads-in-traces.md)).

## Reference

| Name | What it is |
| --- | --- |
| [`Buckets`](https://pkg.go.dev/github.com/evcorehq/ocpp/internal/rpctelemetry#Buckets) | Buckets returns the bucket bounds, in seconds, that the semantic conventions advise for the duration of a request, and 30 seconds: a command waits that long for a station. |
| [`Recorder`](https://pkg.go.dev/github.com/evcorehq/ocpp/internal/rpctelemetry#Recorder) | Recorder records the calls of one program. |
| [`New`](https://pkg.go.dev/github.com/evcorehq/ocpp/internal/rpctelemetry#New) | New returns a Recorder on the providers of the program. |
| [`Trusted`](https://pkg.go.dev/github.com/evcorehq/ocpp/internal/rpctelemetry#Trusted) | Trusted reports whether the caller behind ctx may set the trace. |
| [`Key`](https://pkg.go.dev/github.com/evcorehq/ocpp/internal/rpctelemetry#Key) | Key is the name of the metadata and of the HTTP header with the trace of the caller (W3C Trace Context). |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp/internal/rpctelemetry).
This package is part of [`ocpp`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
