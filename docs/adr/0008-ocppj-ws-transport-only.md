# ADR 0008: ocppj-ws is only the transport layer

- **Status:** Accepted
- **Date:** 2026-12-20

## Context

A websocket package for OCPP tends to grow: parsing, pending calls,
authentication. Then nobody else can use it under a simulator, a logger or
another CSMS. The maintainer's rule, 2026-12-20: the websocket package must be
only the transport layer.

## Decision

evcorehq/ocppj-ws (Go package `ocppjws`) moves OCPP-J text between a station and
its caller, and understands none of it.

It does:

- Serve the WebSocket on the CSMS side, as an HTTP handler. Its caller owns the
  listener and the TLS configuration.
- Read the station identity from the last segment of the URL path (OCPP-J
  3.1.1).
- Before the upgrade, show its caller the facts: identity, offered subprotocols,
  TLS state, client certificate, Authorization header. The caller accepts or
  refuses and picks the subprotocol.
- Move text frames in both directions, unread.
- Keep the connection healthy: ping and pong, compression (RFC 7692), a message
  size limit, a clean close.

It never parses or validates an OCPP-J message, tracks a CALL, decides which
connection wins, decides whether a station may connect, knows which stations
exist, picks a version engine, or speaks the gateway contract.

## Consequences

- ocppj-ws imports one websocket library (github.com/coder/websocket) and the
  standard library. It imports no other piece and no primitive library.
- The gateway is the only program of the engine that imports it.
- An OCPP smart proxy in Elixir or Erlang comes later (M6). It is not part of
  this piece.
