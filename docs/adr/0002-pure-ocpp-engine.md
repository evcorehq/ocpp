# ADR 0002: A pure OCPP engine for the CSMS side

- **Status:** Accepted
- **Date:** 2026-12-01

## Context

Many CSMS products implement OCPP inside their business code. Each one
re-implements the protocol, with its own gaps. CitrineOS shows another shape: an
OCPP layer that others build their CSMS on. The goal is a Go engine in that
role, educational and strict to the spec.

## Decision

The engine is a pure OCPP engine for the CSMS side. It does what the spec says a
CSMS does at the protocol level, and nothing more. It is not a CSMS.

- It stores stations, their credentials and the protocol state each station
  reported.
- It stores no users, tariffs, billing data or authorization lists. Those stay
  with the CSMS that consumes the engine.
- It is a partner to CSMS builders, not a competitor.
- The charging station side is out of scope.

## Consequences

- Every business answer comes from the CSMS through the Decider
  ([ADR 0016](0016-decider-is-a-csms-service.md)).
- The engine needs clear APIs for the CSMS ([ADR 0014](0014-apis-in-proto.md)).
- A feature request that needs business data belongs in the CSMS, or in the
  reference CSMS as an example.
