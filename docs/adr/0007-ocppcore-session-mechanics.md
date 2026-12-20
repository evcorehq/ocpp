# ADR 0007: ocppcore holds the shared session mechanics

- **Status:** Accepted
- **Date:** 2026-12-20

## Context

The three versions share the OCPP-J session rules: one CALL in flight per
direction, timeouts, message order, and in 2.1 SEND and CALLRESULTERROR. An
earlier plan kept these in a core module inside evcorehq/ocpp. That made a
repository cycle: ocpp imports ocpp16, and ocpp16 imports ocpp/core.

## Decision

A separate repository, evcorehq/ocppcore, holds the session mechanics that every
version shares: pending CALLs per direction, timeouts, queues, SEND and
CALLRESULTERROR. It knows no message name. It depends on the standard library
only.

The store, Decider and events interfaces are version specific. They live in each
version engine, not in ocppcore.

## Consequences

- The cycle is gone: ocppcore sits below the version engines, and this
  repository sits above them.
- ocppcore keeps the session state behind a store port, because the core is
  stateless ([ADR 0012](0012-stateless-core.md)).
