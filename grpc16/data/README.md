# data

```go
import "github.com/evcorehq/ocpp/grpc16/data"
```

Package data is the part of the Data API for OCPP 1.6: [Source] is the
[github.com/evcorehq/ocpp/grpcapi/data.Source] of the version.

It reads the state that the engine stored through the [Reader] port, and changes
nothing. State gives the last BootNotification, and the last StatusNotification
and meter value of each connector. Transaction gives one transaction with its
meter values, and Transactions the transactions of a Charge Point, the newest
first.

Package memstore of ocpp16 implements the port in memory, and package postgres
of this module on PostgreSQL.

## Example

The source answers from the store. The server of the Data API has one for each
OCPP version.

```go
ctx := context.Background()
memory := memstore.New()

err := memory.SaveChargePoint(ctx, chargepoint.New("CP001"))
if err != nil {
    fmt.Println(err)

    return
}

response, err := data.NewSource(memory).State(ctx, "CP001")
if err != nil {
    fmt.Println(err)

    return
}

fmt.Println(response.GetOcpp16().GetStationId())
```

Output:

```text
CP001
```

## Reference

| Name | What it is |
| --- | --- |
| [`Reader`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/data#Reader) | Reader reads the state that the engine stored. |
| [`Source`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/data#Source) | Source is the data.Source of OCPP 1.6. |
| [`NewSource`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/data#NewSource) | NewSource returns a Source that answers from reader. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/data).
This package is part of [`ocpp`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Reader]: https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/data#Reader
[Source]: https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/data#Source
[github.com/evcorehq/ocpp/grpcapi/data.Source]: https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/data#Source
