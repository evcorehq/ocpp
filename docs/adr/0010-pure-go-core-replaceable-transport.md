# ADR 0010: A pure Go core with a replaceable transport

- **Status:** Accepted
- **Date:** 2026-12-19

## Context

The websocket layer could be written in Go, or in a runtime built for many
long-lived connections, such as Elixir. The core needs one OCPP-J parser per
version, and it must not depend on what holds the socket.

## Decision

- D1 (decided 2026-12-02): the core is pure Go. The websocket layer is
  replaceable by a proxy, for example in Elixir, through one gateway contract.
- D3 (decided 2026-12-19): the engine parses OCPP-J. A gateway or proxy moves
  raw text only.

## Consequences

- The Go gateway and a later Elixir proxy speak the same contract.
- Every OCPP-J rule is enforced in one place: the version engine, through the
  OCPP-J library of its version.
- Open point for the M1 recovery ADR: a gateway that must answer a CALL left in
  flight with CALLERROR would need the OCPP-J envelope. Under D3 it cannot, so
  the station's own timeout and retry cover that CALL.
