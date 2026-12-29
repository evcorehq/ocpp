# events

```go
import "github.com/evcorehq/ocpp/grpc16/events"
```

Package events turns the domain events of OCPP 1.6 into events of the Events
API: [NewEvent] gives the message of [github.com/evcorehq/ocppapi/events] with
what a Charge Point reported, in the form of OCPP 1.6 ([ADR
0014](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0014-apis-in-proto.md)
and [ADR
0044](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0044-one-api-for-every-version.md)).

A store that keeps the proto form uses it when it saves the event. The server in
[github.com/evcorehq/ocpp/grpcapi/events] sends the events to the CSMS.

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

happened := event.GetOcpp16()
fmt.Println(event.GetStationId(), happened.GetConnected().GetSubprotocol())
```

Output:

```text
CP001 ocpp1.6
```

## Reference

| Name | What it is |
| --- | --- |
| [`NewEvent`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/events#NewEvent) | NewEvent returns the proto form of a saved domain event. |
| [`ErrUnknownEvent`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/events#ErrUnknownEvent) | ErrUnknownEvent is returned by NewEvent for an event that the Events API has no message for. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/events).
This package is part of [`ocpp`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[NewEvent]: https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/events#NewEvent
[github.com/evcorehq/ocpp/grpcapi/events]: https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/events
[github.com/evcorehq/ocppapi/events]: https://pkg.go.dev/github.com/evcorehq/ocppapi/events
