# 0007. ocppcore holds the shared session mechanics

- Status: Accepted
- Date: 2026-12-20
- Changed by: [0042](0042-spec-rules-in-ocppcore.md), which widens what ocppcore
  holds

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

Two different store ports exist, and they must not be confused:

- The session store, in ocppcore: the pending CALL of each direction, the last
  message id, and the message ids it has seen for dedupe. It knows no message
  name.
- The domain store, in each version engine: the repositories of the aggregates
  and the read models. The Decider and events interfaces are also version
  specific and live there.

## Consequences

- The cycle is gone: ocppcore sits below the version engines, and this
  repository sits above them.
- ocppcore keeps the session state behind its session store port, because the
  core is stateless ([ADR 0012](0012-stateless-core.md)). A version engine never
  reaches into it.
