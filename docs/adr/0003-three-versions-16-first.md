# ADR 0003: Three OCPP versions, 1.6 first

- **Status:** Accepted
- **Date:** 2026-12-19

## Context

Chargers in the field speak OCPP 1.6, 2.0.1 and 2.1. The primitive libraries
(types, messages, OCPP-J) are released for 1.6. For 2.0.1 and 2.1 the types and
messages are released, and the OCPP-J libraries ocpp201j and ocpp21j are being
built.

## Decision

The engine supports OCPP 1.6, 2.0.1 and 2.1 (decided 2026-12-01). OCPP 1.6 comes
first (decided 2026-12-19).

The 1.6 milestones follow the three 1.6 certification profiles: Core, Smart
Charging and Advanced Security. 2.0.1 and 2.1 follow once their OCPP-J libraries
exist.

## Consequences

- Each version has its own engine repository: evcorehq/ocpp16, evcorehq/ocpp201
  and evcorehq/ocpp21.
- The core picks the version engine by the websocket subprotocol.
- The versions share no model ([ADR 0019](0019-ddd-and-cqrs.md)). Only the
  session mechanics are shared ([ADR 0007](0007-ocppcore-session-mechanics.md)).
