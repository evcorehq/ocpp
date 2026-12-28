// Package events is the Events API of OCPP 2.0.1: [Server] sends what the
// Charging Stations reported to the CSMS, as the EventsService defined in
// [github.com/evcorehq/ocppapi/ocpp201/events] ([ADR 0014] and [ADR 0015]).
//
// The store saves each domain event with the state change it describes, in
// its outbox. The Server reads that outbox through the [Log] port, so it
// holds no state: any instance can serve any subscriber. The subscriber keeps
// the id of the last event it handled. When it comes back, it sends that id
// in after_event_id to go on from there. An empty id starts with the oldest
// event.
//
// [NewEvent] turns a domain event into its proto form. A store that keeps the
// proto form uses it when it saves the event.
//
// [ADR 0014]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0014-apis-in-proto.md
// [ADR 0015]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0015-command-api-per-version.md
package events
