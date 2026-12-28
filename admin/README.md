# admin

```go
import "github.com/evcorehq/ocpp/admin"
```

Package admin serves the Administration API of the engine (ocppapi, package
admin): the stations that may connect, with the security profile and the
password of each. Every OCPP version shares it ([ADR
0015](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0015-command-api-per-version.md)).

[Server] checks each request, keeps the stations in the registry
([registry.Store]) and asks the gateway link which of them are connected.

[Server] serves the stations of one operator, so an engine has one for each
([ADR
0040](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0040-operators.md)).
[OperatorServer] manages the operators themselves, in an [operator.Store].

The API never returns a password that the caller gave. It returns one that the
engine made, once: the engine keeps only a salted hash (OCPP 1.6 Security
Whitepaper, A01.FR.08). The same goes for the API token of an operator.

## Example

Add an operator. Its stations connect to the subdomain with the slug, and its
software uses the token, which the API shows only now.

```go
server := admin.NewOperatorServer(operator.NewMemory())

created, err := server.CreateOperator(
    context.Background(),
    &pb.CreateOperatorRequest{Name: "Energía Sur"},
)
if err != nil {
    fmt.Println(err)

    return
}

fmt.Println(created.GetOperator().GetSlug())
fmt.Println(created.GetApiToken() != "")
```

Output:

```text
energia-sur
true
```

## Reference

| Name | What it is |
| --- | --- |
| [`Link`](https://pkg.go.dev/github.com/evcorehq/ocpp/admin#Link) | Link is the part of the gateway link that the API needs. |
| [`OperatorServer`](https://pkg.go.dev/github.com/evcorehq/ocpp/admin#OperatorServer) | OperatorServer is the OperatorService (docs/adr/0040). |
| [`NewOperatorServer`](https://pkg.go.dev/github.com/evcorehq/ocpp/admin#NewOperatorServer) | NewOperatorServer returns an OperatorServer on the store of the operators. |
| [`Server`](https://pkg.go.dev/github.com/evcorehq/ocpp/admin#Server) | Server is the AdministrationService. |
| [`NewServer`](https://pkg.go.dev/github.com/evcorehq/ocpp/admin#NewServer) | NewServer returns a Server on the registry and the gateway link. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp/admin).
This package is part of [`ocpp`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[OperatorServer]: https://pkg.go.dev/github.com/evcorehq/ocpp/admin#OperatorServer
[Server]: https://pkg.go.dev/github.com/evcorehq/ocpp/admin#Server
[operator.Store]: https://pkg.go.dev/github.com/evcorehq/ocpp/operator#Store
[registry.Store]: https://pkg.go.dev/github.com/evcorehq/ocppcore/registry#Store
