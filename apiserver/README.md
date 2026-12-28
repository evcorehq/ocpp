# apiserver

```go
import "github.com/evcorehq/ocpp/apiserver"
```

Package apiserver serves the APIs of the core on one address, in three forms
([ADR
0014](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0014-apis-in-proto.md),
[ADR
0024](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0024-ai-first.md)):

- gRPC: the services that the program registered on its [Services].
- REST, under /v1/: the same services through grpc-gateway. The OpenAPI document
  is at /openapi.json.
- MCP, at /mcp: the tools of package github.com/evcorehq/ocppapi/mcp, over the
  Streamable HTTP transport, without sessions.

A gRPC client speaks HTTP/2 from its first byte, so the first bytes of a
connection tell whether it goes to the gRPC server or to the HTTP/1.1 server of
REST and MCP. These two call the gRPC server over a connection inside the
process, so an operation gives the same answer in every form.

Each request sends the token of the API as "Authorization: Bearer \<token>"
([ADR
0034](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0034-api-token-over-tls.md)).
Only the gRPC health service needs none. The token selects the implementation of
each service: [Access] finds the Services of the operator behind the token ([ADR
0040](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0040-operators.md)). A
service that they do not have answers PERMISSION_DENIED. [OneToken] is the
Access for a server with one token. The server also refuses a request that a web
page of another site sends.

[Telemetry] records each request ([ADR
0037](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0037-opentelemetry.md)).
A client with the token can send a traceparent, and the request is then part of
its trace. An event stream is recorded until its first event only.

[TLSConfig] is the configuration of a listener with TLS.

## Example

Serve gRPC services as REST and MCP too, on one address.

```go
ctx := context.Background()

// Each request must send this token. Take a random one, for example
// from "openssl rand -hex 32".
const token = "0123456789abcdef0123456789abcdef"

// Register the services of ocppapi here.
services := new(apiserver.Services)

server, err := apiserver.New(
    ctx, services, apiserver.OneToken(token, services), slog.Default(),
    // The program gives its OpenTelemetry providers, or none.
    apiserver.Telemetry{Tracers: nil, Meters: nil, Payloads: false},
)
if err != nil {
    fmt.Println(err)

    return
}

listener, err := new(net.ListenConfig).Listen(ctx, "tcp", "127.0.0.1:0")
if err != nil {
    fmt.Println(err)

    return
}

served := make(chan error)

go func() { served <- server.Serve(ctx, listener) }()

request, err := http.NewRequestWithContext(
    ctx, http.MethodGet,
    "http://"+listener.Addr().String()+"/openapi.json", http.NoBody,
)
if err != nil {
    fmt.Println(err)

    return
}

request.Header.Set("Authorization", "Bearer "+token)

answer, err := http.DefaultClient.Do(request)
if err != nil {
    fmt.Println(err)

    return
}

_ = answer.Body.Close()

fmt.Println(answer.Status)

// Stop: close the listener first, then let the open requests end.
_ = listener.Close()

server.Shutdown(ctx)
fmt.Println(<-served)
```

Output:

```text
200 OK
<nil>
```

## Reference

| Name | What it is |
| --- | --- |
| [`TLSConfig`](https://pkg.go.dev/github.com/evcorehq/ocpp/apiserver#TLSConfig) | TLSConfig returns the TLS configuration of a listener for Server.Serve: TLS 1.2 or later, with certificate. |
| [`Access`](https://pkg.go.dev/github.com/evcorehq/ocpp/apiserver#Access) | Access finds the services that a token gives (docs/adr/0040). |
| [`OneToken`](https://pkg.go.dev/github.com/evcorehq/ocpp/apiserver#OneToken) | OneToken returns an Access where only token gives services. |
| [`Server`](https://pkg.go.dev/github.com/evcorehq/ocpp/apiserver#Server) | Server serves gRPC services in three forms. |
| [`New`](https://pkg.go.dev/github.com/evcorehq/ocpp/apiserver#New) | New returns a Server for services. |
| [`Services`](https://pkg.go.dev/github.com/evcorehq/ocpp/apiserver#Services) | Services holds gRPC services, as a grpc.Server does, without serving them. |
| [`Telemetry`](https://pkg.go.dev/github.com/evcorehq/ocpp/apiserver#Telemetry) | Telemetry holds the OpenTelemetry providers of the program (docs/adr/0037). |
| [`ErrUnknownToken`](https://pkg.go.dev/github.com/evcorehq/ocpp/apiserver#ErrUnknownToken) | ErrUnknownToken reports a token that gives no services. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp/apiserver).
This package is part of [`ocpp`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Access]: https://pkg.go.dev/github.com/evcorehq/ocpp/apiserver#Access
[OneToken]: https://pkg.go.dev/github.com/evcorehq/ocpp/apiserver#OneToken
[Services]: https://pkg.go.dev/github.com/evcorehq/ocpp/apiserver#Services
[TLSConfig]: https://pkg.go.dev/github.com/evcorehq/ocpp/apiserver#TLSConfig
[Telemetry]: https://pkg.go.dev/github.com/evcorehq/ocpp/apiserver#Telemetry
