# ADR 0012: A stateless core

- **Status:** Accepted
- **Date:** 2026-12-20

## Context

The maintainer's rule, 2026-12-20: "Its important desing a system stateless,
which can scale up or down in terms of nodes/vm/instances must no affect the
connection of the chargers". The spec's order rules must still hold.

## Decision

The core holds no state in memory. Every core instance can handle any station.

- The OCPP session state lives in PostgreSQL: the open CALL of each direction,
  the last message id, the station's version and its security profile.
- One core instance serves a station at a time, through the queue port
  ([ADR 0011](0011-gateway-contract-over-queue.md)). So OCPP-J's order rules
  hold without memory: one CALL in flight per direction per station, and a
  CALLRESULT on the wire before the next CALL.
- Delivery is at least once. The core checks the OCPP message id, so a repeated
  message is not applied twice.

## Consequences

- A core instance can start, stop or crash at any moment, and no station
  notices.
- The gateway is the only part that holds state: the sockets. A gateway node
  drains before removal: it stops taking new stations and closes its sockets a
  few at a time.
- Every session operation reads and writes the store. Its cost is measured by
  the M6 load tests.
