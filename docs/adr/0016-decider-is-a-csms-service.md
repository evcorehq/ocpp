# ADR 0016: The Decider is a service the CSMS implements

- **Status:** Accepted
- **Date:** 2026-12-19

## Context

Some station messages need a business answer: may this idTag charge, what
heartbeat interval does this station get. The engine is not a CSMS
([ADR 0002](0002-pure-ocpp-engine.md)). An earlier design had a built-in Decider
that stored idTags, which is CSMS data inside the engine.

## Decision

- D7 (decided 2026-12-19): the Decider is a gRPC service that the CSMS
  implements. The engine calls it with a deadline.
- Business answers with no CSMS (decided 2026-12-20): the engine stores no
  idTags and has no built-in Decider. Alone, it sends the spec fallback
  ([ADR 0017](0017-decider-fallback-per-message.md)).
- A reference CSMS outside the engine, in evcorehq/reference-csms, gives the
  business answers in a demo: a Decider with a token table, a token API and
  operator commands.
- Station identity and credentials stay in the engine, because the security
  profiles need them.

## Consequences

- The Decider address is optional. With none, every message that needs a
  business answer gets its fallback.
- The Decider answers more than accept or reject. It also fills fields such as
  totalCost, personalMessage, idTokenInfo and transactionLimit where the spec
  has them.
- The reference CSMS carries no test-only code.
