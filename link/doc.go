// Package link is the core side of the gateway contract: it serves the charging
// station connections that a gateway node holds.
//
// The gateway and the core are two programs ([ADR 0009]). The gateway holds the
// station sockets and moves raw text. It puts a Connect, Frame or Closed
// message on the queue port for each event of a socket, and the core answers
// with ConnectResult, Send and Close ([ADR 0011]). The messages are those of
// package github.com/evcorehq/ocppapi/gateway.
//
// A [Hub] takes the messages for the core from the queue port (package
// github.com/evcorehq/ocppqueue, [ADR 0043]). A gateway message names the
// operator of the station by its slug, and the hub passes it to the [Server] of
// that operator ([ADR 0040]). It refuses a station of an unknown operator with
// HTTP 404. The hub also ends the connections of a gateway node that is gone,
// which it knows from the heartbeats in a [Nodes] store.
//
// The queue hands out one message of a station at a time. So what changes a
// station goes through it, also what another instance of the core wants:
// [Server.Post] and [Server.Remove] put work there, any instance does it, and
// [Replies] brings the result back. Only [Hub.CheckNodes] ends connections
// without a turn, since their gateway node sends nothing any more.
//
// A Server has the stations of one operator, so two operators can use the same
// station identity. It:
//
//   - answers Connect: it looks the station up in the registry, picks the
//     version [Engine] by the first subprotocol the station offered that the
//     core serves (OCPP-J 1.6 section 3.2), and sends ConnectResult. It refuses
//     a station with HTTP 404 when the registry does not have it, or when the
//     engine does not allow its identity;
//   - closes the older connection when a station connects again, because the
//     newest connection wins ([ADR 0013]);
//   - passes each Frame of the open connection to its engine. It drops a Frame
//     of an older connection and closes that socket;
//   - closes a connection that its engine refuses with [ErrRefused];
//   - tells the engine when the connection closed, or when its gateway node is
//     gone or restarted ([ADR 0030] section 5).
//
// Every Frame and Closed carries the station, the connection, the gateway node
// and the agreed subprotocol, so a core that lost its routes, for example in a
// restart, rebuilds them from the next message ([ADR 0030] section 4).
//
// The server knows no OCPP message name. It passes raw frames; the version
// engine parses them. An engine sends frames back through [Server.Send].
//
// [Telemetry] records a trace for each gateway message, and its wait in the
// queue ([ADR 0037]). The trace comes from the gateway in the traceparent of
// the message, and goes back to it with each answer.
//
// The Server keeps the route of each connected station (which gateway node,
// which connection, which subprotocol) in a [Routes] store, not in its own
// memory, so that any core instance can serve any station ([ADR 0012]). Package
// postgres holds the stores of the core program, and [MemoryRoutes] and
// [MemoryNodes] are the in-memory stores.
//
// [ADR 0009]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0009-gateway-apart-from-core.md
// [ADR 0011]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0011-gateway-contract-over-queue.md
// [ADR 0012]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0012-stateless-core.md
// [ADR 0013]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0013-duplicate-connection-newest-wins.md
// [ADR 0030]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0030-gateway-link-recovery-and-contract.md
// [ADR 0037]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0037-opentelemetry.md
// [ADR 0040]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0040-operators.md
// [ADR 0043]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0043-queue-drivers.md
package link
