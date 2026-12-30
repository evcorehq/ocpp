# events

```go
import "github.com/evcorehq/ocpp/grpcapi/events"
```

Package events is the Events API of the engine: [Server] sends what the stations
reported to the CSMS, as the EventsService defined in
[github.com/evcorehq/ocppapi/events] ([ADR
0014](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0014-apis-in-proto.md)
and [ADR
0044](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0044-one-api-for-every-version.md)).

One stream has the events of the stations of every OCPP version. Each event has
the form of the version that the station speaks.

The store saves each domain event with the state change it describes, in its
outbox. The Server reads that outbox through the [Log] port, so it holds no
state: any instance can serve any subscriber. The subscriber keeps the id of the
last event it handled. When it comes back, it sends that id in after_event_id to
go on from there. An empty id starts with the oldest event.

The package reference also explains:

- [Periodic event streams](https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/events#hdr-Periodic_event_streams)

## Example

The core serves the EventsService. The Log reads the outbox of its store.

```go
var log events.Log // the outbox of the store

server := grpc.NewServer()
pb.RegisterEventsServiceServer(server, events.NewServer(log))

name := pb.EventsService_ServiceDesc.ServiceName
_, served := server.GetServiceInfo()[name]
fmt.Println(served)
```

Output:

```text
true
```

## Reference

| Name | What it is |
| --- | --- |
| [`Log`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/events#Log) | Log reads the events that the store saved, in the order it saved them. |
| [`Server`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/events#Server) | Server is the EventsService: the events of the stations of every OCPP version. |
| [`NewServer`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/events#NewServer) | NewServer returns a Server that sends the events of log. |
| [`ErrInvalidEventId`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/events#ErrInvalidEventId) | ErrInvalidEventId is the error a Log returns when an event id is not one that it gave. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/events).
This package is part of [`ocpp`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Log]: https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/events#Log
[Server]: https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/events#Server
[github.com/evcorehq/ocppapi/events]: https://pkg.go.dev/github.com/evcorehq/ocppapi/events
