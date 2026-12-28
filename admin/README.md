# admin

[![Go Reference](https://pkg.go.dev/badge/github.com/evcorehq/ocpp/admin.svg)](https://pkg.go.dev/github.com/evcorehq/ocpp/admin)

Package `admin` serves the Administration API: which stations may connect, with
which password and security profile, and which operators share the engine. Every
OCPP version uses the same API.

| Type | Service of [ocppapi](https://github.com/evcorehq/ocppapi) | For |
| --- | --- | --- |
| `Server` | `AdministrationService` | The stations of one operator. The engine has one `Server` for each operator |
| `OperatorServer` | `OperatorService` | The operators. Only the default operator may call it, which [`apiserver`](../apiserver) checks |

## Use it

```go
server := admin.NewServer(stations, link)
adminpb.RegisterAdministrationServiceServer(services, server)
```

`stations` is a `registry.Store` of
[ocppcore](https://github.com/evcorehq/ocppcore/tree/main/registry). `link` is a
port with two methods: it tells which stations are connected, and it removes a
station. The core gives it the [`link`](../link) server.

## Secrets

The API returns a password or a token only when the engine made it, and only
once. The engine keeps a salted hash of a password and the hash of a token, so
nobody can read them back. A lost one gets replaced: `SetAuthorizationKey` or
`ReplaceOperatorToken`.

## Files

| File | What it holds |
| --- | --- |
| `server.go` | The stations |
| `operators.go` | The operators |

[Back to ocpp](../README.md)
