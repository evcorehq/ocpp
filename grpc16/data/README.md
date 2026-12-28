# data

```go
import "github.com/evcorehq/ocpp/grpc16/data"
```

Package data serves the Data API of OCPP 1.6 over gRPC: the DataService of
github.com/evcorehq/ocppapi/ocpp16/data.

[Server] reads the state that the engine stored through the [Reader] port, and
changes nothing. GetChargePoint gives the last BootNotification, and the last
StatusNotification and meter value of each connector. GetTransaction gives one
transaction with its meter values, and ListTransactions the transactions of a
Charge Point, the newest first.

Package memstore of ocpp16 implements the port in memory, and package postgres
of this module on PostgreSQL.

## Example

The server answers from the store. A program registers it on its gRPC server
with RegisterDataServiceServer.

```go
ctx := context.Background()
memory := memstore.New()

err := memory.SaveChargePoint(ctx, chargepoint.New("CP001"))
if err != nil {
    fmt.Println(err)

    return
}

response, err := data.NewServer(memory).GetChargePoint(
    ctx, &pb.GetChargePointRequest{StationId: "CP001"},
)
if err != nil {
    fmt.Println(err)

    return
}

fmt.Println(response.GetChargePoint().GetStationId())
```

Output:

```text
CP001
```

## Reference

| Name | What it is |
| --- | --- |
| [`Reader`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/data#Reader) | Reader reads the state that the engine stored. |
| [`Server`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/data#Server) | Server is the DataService of OCPP 1.6. |
| [`NewServer`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/data#NewServer) | NewServer returns a Server that answers from reader. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/data).
This package is part of [`ocpp`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Reader]: https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/data#Reader
[Server]: https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/data#Server
