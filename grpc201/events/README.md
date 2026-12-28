# grpc201/events

[![Go Reference](https://pkg.go.dev/badge/github.com/evcorehq/ocpp/grpc201/events.svg)](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc201/events)

Package `events` serves the Events API of OCPP 2.0.1: a stream of what the
Charging Stations report. A subscriber that comes back gives the id of the last
event that it handled, and misses none.

```go
pb.RegisterEventsServiceServer(server, events.NewServer(log))
```

`Log` is the one port: it returns the events after an id. The store of the
engine saves each event together with the change that it describes, so no event
gets lost and none tells of a change that did not happen. `Server` holds no
state, so any instance can serve any subscriber.

A `Log` has one hard rule: an event must never appear before one that `After`
has already returned. A subscriber would miss it.

`NewEvent` turns an event of the engine into its proto form. `EventLog201` of
[`postgres`](../../postgres) is a `Log`.

A subscriber can get an event twice, when it stopped before it stored the id.
Use the id of the event to skip it.

[Back to ocpp](../../README.md)
