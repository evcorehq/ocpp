// Package link is the core side of the gateway contract: it serves the
// charging station connections that a gateway node holds.
//
// The gateway and the core are two programs (docs/adr/0009). The gateway
// holds the station sockets and moves raw text. It puts a Connect, Frame or
// Closed message on the queue port for each event of a socket, and the core
// answers with ConnectResult, Send and Close (docs/adr/0011). The messages
// are those of package github.com/evcorehq/ocppapi/gateway.
//
// A [Server] reads the gateway messages from a [Queue] and:
//
//   - answers Connect: it looks the station up in the registry, picks the
//     version [Engine] by the first subprotocol the station offered that
//     the core serves (OCPP-J 1.6 section 3.2), and sends ConnectResult;
//   - closes the older connection when a station connects again, because
//     the newest connection wins (docs/adr/0013);
//   - passes each Frame of the current connection to its engine, and drops
//     a Frame of an older connection;
//   - tells the engine when the connection closed.
//
// The server knows no OCPP message name. It passes raw frames; the version
// engine parses them. An engine sends frames back through [Server.Send].
//
// The server keeps the route of each connected station (which gateway
// node, which connection, which subprotocol) in a [Routes] store, not in
// its own memory, so that any core instance can serve any station
// (docs/adr/0012). [MemoryRoutes] is the in-memory store.
package link
