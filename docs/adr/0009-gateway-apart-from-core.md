# 0009. The gateway always runs apart from the core

- Status: Accepted
- Date: 2026-12-20
- Changed by: [0049](0049-small-install-in-one-program.md): a small install joins
  both in one program

## Context

The station socket must survive a restart or a deploy of the core. Otherwise
every deploy disconnects every station and a reconnect storm follows. An
in-process mode would be a second code path to test and keep.

Two homes for the gateway program were weighed: its own repository, or a second
binary inside evcorehq/ocpp. The own repository won, and evcorehq/ocpp-gateway
exists since 2026-12-20.

## Decision

The websocket gateway and the core are always two programs, from M1, with no
in-process mode (decided 2026-12-20).

- The gateway holds the station sockets through ocppj-ws, and moves raw text
  ([ADR 0010](0010-pure-go-core-replaceable-transport.md)).
- The core, this repository, opens no websocket. It serves the gateway contract.
- They talk through the gateway contract: Connect, ConnectResult, Frame, Send,
  Closed and Close ([ADR 0011](0011-gateway-contract-over-queue.md)).
- TLS ends at the gateway. It passes the credentials and certificate facts to
  the core, which decides.
- The gateway is its own piece, in evcorehq/ocpp-gateway.

## Consequences

- A core restart does not disconnect a station.
- A gateway restart disconnects its stations, and they reconnect.
- M1 carries the link and its recovery rules, as an ADR with tests, before its
  first test case passes.
- The pieces stay libraries: another project can still join ocppj-ws, ocppcore
  and a version engine in one process. The engine's own two programs do not.
