# ADR 0013: Duplicate connection: the newest wins

- **Status:** Accepted
- **Date:** 2026-12-19

## Context

A station can open a second connection while the first one still looks open, for
example after a network change. The OCPP spec does not say which one the CSMS
keeps.

## Decision

D6: when a station connects twice, the newest connection wins and the old one is
closed.

## Consequences

- The core sends Close for the old connection through the gateway contract.
- A pending CALL on the old connection follows the session rules of ocppcore.
- The behaviour is checked against EVerest and CitrineOS in M1; a difference
  goes to the discrepancy log.
