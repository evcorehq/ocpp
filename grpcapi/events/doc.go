// Package events is the Events API of the engine: [Server] sends what the
// stations reported to the CSMS, as the EventsService defined in
// [github.com/evcorehq/ocppapi/events] ([ADR 0014] and [ADR 0044]).
//
// One stream has the events of the stations of every OCPP version. Each event
// has the form of the version that the station speaks.
//
// The store saves each domain event with the state change it describes, in
// its outbox. The Server reads that outbox through the [Log] port, so it
// holds no state: any instance can serve any subscriber. The subscriber keeps
// the id of the last event it handled. When it comes back, it sends that id
// in after_event_id to go on from there. An empty id starts with the oldest
// event.
//
// # Periodic event streams
//
// A NotifyPeriodicEventStream of OCPP 2.1 has only the id of its stream and the
// values. The subscriber joins them with their monitor, as the spec asks of the
// CSMS (N11.FR.04 and N11.FR.08): the event of the OpenPeriodicEventStream with
// the same id names the variableMonitoringId, and the monitor has the
// component, the variable and the severity. A ClosePeriodicEventStream ends the
// stream.
//
// [ADR 0014]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0014-apis-in-proto.md
// [ADR 0044]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0044-one-api-for-every-version.md
package events
