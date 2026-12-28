# apiserver

[![Go Reference](https://pkg.go.dev/badge/github.com/evcorehq/ocpp/apiserver.svg)](https://pkg.go.dev/github.com/evcorehq/ocpp/apiserver)

Package `apiserver` serves gRPC services on one address in three forms, so a
service is written once:

| Form | Where | Made from |
| --- | --- | --- |
| gRPC | The address itself | The services that the program registers |
| REST | `/v1/`, and the OpenAPI document at `/openapi.json` | The same services, through grpc-gateway |
| MCP | `/mcp` | The same services, as one tool for each operation |

## How a request goes through

```text
connection --> first bytes --+-- HTTP/2 preface --> gRPC server --> token --> service
                             |                          ^
                             +-- HTTP/1.1 --> REST, MCP-+  (inside the process)
```

REST and MCP call the gRPC server, so an operation checks the same token and
gives the same answer in each form.

`Access` turns the token into the services of one operator. A server with one
token uses `OneToken`:

```go
server, err := apiserver.New(
    ctx, services, apiserver.OneToken(token, services), logger, telemetry,
)
defer server.Shutdown(ctx)

err = server.Serve(ctx, listener)
```

Only the gRPC health service needs no token. The server also refuses the request
of a web page from another site.

## Files

| File | What it holds |
| --- | --- |
| `apiserver.go` | `Server`: start, serve, stop |
| `listener.go` | Splits gRPC from HTTP/1.1 by the first bytes |
| `services.go`, `token.go` | `Services`, `Access` and the check of the token |
| `web.go`, `mcp.go` | The REST and the MCP form |
| `telemetry.go` | The trace and the metrics of each request |

[Back to ocpp](../README.md)
