# data

```go
import "github.com/evcorehq/ocpp/grpcapi/data"
```

Package data is the Data API of the engine: [Server] implements the DataService
defined in [github.com/evcorehq/ocppapi/data] ([ADR
0014](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0014-apis-in-proto.md)
and [ADR
0044](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0044-one-api-for-every-version.md)).

The Server reads the state that the engine stored, and changes nothing. GetState
gives what a station reported last. GetTransaction gives one transaction,
ListTransactions the transactions of a station, the newest first, and
ListVariables its device model.

Each OCPP version has its own state, so each one has a [Source]. The packages
grpc16/data, grpc201/data and grpc21/data have them. The answers keep the form
of the version in which the station reported. A station can change its version,
for example with new firmware, and then more than one Source knows it.

## Example

The core serves the DataService with one source for each OCPP version.

```go
var versions api.Versions // the last connections of the stations

sources := map[translate.Version]api.Source{
    translate.OCPP16: data.NewSource(memstore.New()),
}

server := grpc.NewServer()
pb.RegisterDataServiceServer(server, api.NewServer(versions, sources))

_, served := server.GetServiceInfo()[pb.DataService_ServiceDesc.ServiceName]
fmt.Println(served)
```

Output:

```text
true
```

## Reference

| Name | What it is |
| --- | --- |
| [`DeviceModel`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/data#DeviceModel) | DeviceModel is the Source of an OCPP version that has a device model (OCPP 2.0.1 and 2.1, Part 1). |
| [`Server`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/data#Server) | Server is the DataService, for the stations of every OCPP version. |
| [`NewServer`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/data#NewServer) | NewServer returns a Server that answers from the source of each OCPP version. |
| [`Source`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/data#Source) | Source reads the state of the stations in one OCPP version. |
| [`Variable`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/data#Variable) | Variable is one variable of a device model. |
| [`Versions`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/data#Versions) | Versions knows the OCPP versions of the stations. |
| [`ErrNotFound`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/data#ErrNotFound) | ErrNotFound reports a station or a transaction that is not stored. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/data).
This package is part of [`ocpp`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Server]: https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/data#Server
[Source]: https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/data#Source
[github.com/evcorehq/ocppapi/data]: https://pkg.go.dev/github.com/evcorehq/ocppapi/data
