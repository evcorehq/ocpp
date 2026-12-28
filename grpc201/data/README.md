# data

```go
import "github.com/evcorehq/ocpp/grpc201/data"
```

Package data serves the Data API of OCPP 2.0.1 over gRPC: the DataService of
[github.com/evcorehq/ocppapi/ocpp201/data].

[Server] reads the state that the engine stored through the [Reader] port, and
changes nothing. GetChargingStation gives the last boot, the status of each
connector and the newest meter values of each EVSE. GetTransaction gives one
transaction with its events, ListTransactions the transactions of a Charging
Station, the newest first, and ListVariables its device model.

Package memstore of ocpp201 implements the port in memory, and package postgres
of this module on PostgreSQL.

## Example

The server answers from the store. A program registers it on its gRPC server
with RegisterDataServiceServer.

```go
ctx := context.Background()
memory := memstore.New()

identity, err := ocpp201j.NewChargingStationIdentity("CS001")
if err != nil {
    fmt.Println(err)

    return
}

err = memory.SaveChargingStation(ctx, chargingstation.New(identity))
if err != nil {
    fmt.Println(err)

    return
}

response, err := data.NewServer(memory).GetChargingStation(
    ctx, &pb.GetChargingStationRequest{StationId: "CS001"},
)
if err != nil {
    fmt.Println(err)

    return
}

fmt.Println(response.GetChargingStation().GetStationId())
```

Output:

```text
CS001
```

## Reference

| Name | What it is |
| --- | --- |
| [`Reader`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc201/data#Reader) | Reader reads the state that the engine stored. |
| [`Server`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc201/data#Server) | Server is the DataService of OCPP 2.0.1. |
| [`NewServer`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc201/data#NewServer) | NewServer returns a Server that answers from reader. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc201/data).
This package is part of [`ocpp`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Reader]: https://pkg.go.dev/github.com/evcorehq/ocpp/grpc201/data#Reader
[Server]: https://pkg.go.dev/github.com/evcorehq/ocpp/grpc201/data#Server
[github.com/evcorehq/ocppapi/ocpp201/data]: https://pkg.go.dev/github.com/evcorehq/ocppapi/ocpp201/data
