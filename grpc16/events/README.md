# events

```go
import "github.com/evcorehq/ocpp/grpc16/events"
```

Package events is the Events API of OCPP 1.6: [Server] sends what the Charge
Points reported to the CSMS, as the EventsService defined in
[github.com/evcorehq/ocppapi/ocpp16/events] ([ADR
0014](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0014-apis-in-proto.md)
and [ADR
0015](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0015-command-api-per-version.md)).

The store saves each domain event with the state change it describes, in its
outbox. The Server reads that outbox through the [Log] port, so it holds no
state: any instance can serve any subscriber. The subscriber keeps the id of the
last event it handled. When it comes back, it sends that id in after_event_id to
go on from there. An empty id starts with the oldest event.

[NewEvent] turns a domain event into its proto form. A store that keeps the
proto form uses it when it saves the event.

## Example

A store turns each domain event into its proto form, and gives it an id.

```go
event, err := events.NewEvent(domain.Record{
    Event: chargepoint.Connected{
        Identity: "CP001", Subprotocol: "ocpp1.6",
    },
    ReceivedAt: time.Now(),
})
if err != nil {
    fmt.Println(err)

    return
}

event.EventId = "1"

fmt.Println(event.GetStationId(), event.GetConnected().GetSubprotocol())
```

Output:

```text
CP001 ocpp1.6
```

## Reference

| Name | What it is |
| --- | --- |
| [`NewEvent`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/events#NewEvent) | NewEvent returns the proto form of a saved domain event. |
| [`Log`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/events#Log) | Log reads the events that the store saved, in the order it saved them. |
| [`Server`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/events#Server) | Server is the EventsService of OCPP 1.6. |
| [`NewServer`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/events#NewServer) | NewServer returns a Server that sends the events of log. |
| [`ErrInvalidEventId`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/events#ErrInvalidEventId) | ErrInvalidEventId is the error a Log returns when an event id is not one that it gave. |
| [`ErrUnknownEvent`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/events#ErrUnknownEvent) | ErrUnknownEvent is returned by NewEvent for an event that the Events API has no message for. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/events).
This package is part of [`ocpp`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Log]: https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/events#Log
[NewEvent]: https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/events#NewEvent
[Server]: https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/events#Server
[github.com/evcorehq/ocppapi/ocpp16/events]: https://pkg.go.dev/github.com/evcorehq/ocppapi/ocpp16/events
