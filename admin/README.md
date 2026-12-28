# admin

```go
import "github.com/evcorehq/ocpp/admin"
```

Package admin serves the Administration API of the engine (ocppapi, package
admin): the stations that may connect, with the security profile and the
password of each. Every OCPP version shares it (docs/adr/0015).

[Server] checks each request, keeps the stations in the registry
([registry.Store]) and asks the gateway link which of them are connected.

[Server] serves the stations of one operator, so an engine has one for each
(docs/adr/0040). [OperatorServer] manages the operators themselves, in an
[operator.Store].

The API never returns a password that the caller gave. It returns one that the
engine made, once: the engine keeps only a salted hash (OCPP 1.6 Security
Whitepaper, A01.FR.08). The same goes for the API token of an operator.

## Example

The CSMS creates a station on security profile 1 and gets its password once. The
password is 16 to 20 bytes in hexadecimal.

```go
package main

import (
    "context"
    "fmt"

    "github.com/evcorehq/ocpp/admin"
    "github.com/evcorehq/ocpp/registry"
    pb "github.com/evcorehq/ocppapi/admin"
)

// noGateway is the link to the gateway while no station is connected.
type noGateway struct{ stations *registry.Memory }

func (noGateway) Connected(
    context.Context, []string,
) (map[string]bool, error) {
    return map[string]bool{}, nil
}

func (g noGateway) Remove(ctx context.Context, stationID string) error {
    err := g.stations.Delete(ctx, stationID)
    if err != nil {
        return fmt.Errorf("remove station: %w", err)
    }

    return nil
}

// The CSMS creates a station on security profile 1 and gets its password
// once. The password is 16 to 20 bytes in hexadecimal.
func main() {
    const (
        profile  = 1
        shortest = 32 // hexadecimal characters
    )

    stations := new(registry.Memory)
    server := admin.NewServer(stations, noGateway{stations})

    created, err := server.CreateStation(
        context.Background(),
        &pb.CreateStationRequest{
            StationId:          "CS001",
            SecurityProfile:    profile,
            AuthorizationKey:   nil,
            BasicAuthPassword:  nil,
            CertificateSubject: nil,
        },
    )
    if err != nil {
        fmt.Println(err)

        return
    }

    fmt.Println(created.GetStation().GetStationId())
    fmt.Println(len(created.GetAuthorizationKey()) >= shortest)

    _, err = server.GetStation(
        context.Background(),
        &pb.GetStationRequest{StationId: "CS404"},
    )
    fmt.Println(err)
}
```

Output:

```text
CS001
true
rpc error: code = NotFound desc = registry: "CS404": unknown station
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
[registry.Store]: https://pkg.go.dev/github.com/evcorehq/ocpp/registry#Store
