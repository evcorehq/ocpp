# data

```go
import "github.com/evcorehq/ocpp/grpc201/data"
```

Package data is the part of the Data API for OCPP 2.0.1: [Source] is the
[github.com/evcorehq/ocpp/grpcapi/data.DeviceModel] of the version.

It reads the state that the engine stored through the [Reader] port, and changes
nothing. State gives the last boot, the status of each connector and the newest
meter values of each EVSE. Transaction gives one transaction with its events,
Transactions the transactions of a Charging Station, the newest first, and
Variables its device model.

Package memstore of ocpp201 implements the port in memory, and package postgres
of this module on PostgreSQL.

## Example

The source answers from the store. The server of the Data API has one for each
OCPP version.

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

response, err := data.NewSource(memory).State(ctx, "CS001")
if err != nil {
    fmt.Println(err)

    return
}

fmt.Println(response.GetOcpp201().GetStationId())
```

Output:

```text
CS001
```

## Reference

| Name | What it is |
| --- | --- |
| [`Reader`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc201/data#Reader) | Reader reads the state that the engine stored. |
| [`Source`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc201/data#Source) | Source is the data.DeviceModel of OCPP 2.0.1. |
| [`NewSource`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc201/data#NewSource) | NewSource returns a Source that answers from reader. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc201/data).
This package is part of [`ocpp`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Reader]: https://pkg.go.dev/github.com/evcorehq/ocpp/grpc201/data#Reader
[Source]: https://pkg.go.dev/github.com/evcorehq/ocpp/grpc201/data#Source
[github.com/evcorehq/ocpp/grpcapi/data.DeviceModel]: https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/data#DeviceModel
