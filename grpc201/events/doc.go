// Package events turns the domain events of OCPP 2.0.1 into events of the
// Events API: [NewEvent] gives the message of
// [github.com/evcorehq/ocppapi/events] with what a Charging Station reported,
// in the form of OCPP 2.0.1 ([ADR 0014] and [ADR 0044]).
//
// A store that keeps the proto form uses it when it saves the event. The server
// in [github.com/evcorehq/ocpp/grpcapi/events] sends the events to the CSMS.
//
// [ADR 0014]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0014-apis-in-proto.md
// [ADR 0044]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0044-one-api-for-every-version.md
package events
