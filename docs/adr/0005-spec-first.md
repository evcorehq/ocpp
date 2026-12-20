# ADR 0005: Spec first, EVerest second, CitrineOS as the behaviour baseline

- **Status:** Accepted
- **Date:** 2026-12-01

## Context

The spec leaves some choices open, and implementations disagree. The engine
needs a fixed order of sources, so that two contributors settle the same
question the same way.

## Decision

- The OCPP spec decides. The text used is in
  [aasanchez/ocpp.md](https://github.com/aasanchez/ocpp.md) (OCPP16.md,
  OCPP201.md, OCPP21.md), with the published errata.
- Where the spec is silent, EVerest (libocpp) is the second source (decided
  2026-12-01).
- Where the spec leaves a choice to the CSMS, the engine does what CitrineOS
  does. Where CitrineOS and the spec disagree, the spec wins and the difference
  goes to the discrepancy log (decided 2026-12-20).
- The engine never modifies CitrineOS code (decided 2026-12-04). A gap is
  recorded, never patched.
- The engine holds no copy of a spec rule. Each rule lives in the types,
  messages or OCPP-J library of its version.

## Consequences

- Every behaviour cites its spec section, in code comments and in tests.
- A discrepancy with CitrineOS is simple when the engine follows the spec and
  nothing else changes. It is complex, and waits for the maintainer, when
  following the spec could fail a certification test case that CitrineOS passes,
  changes an API or stored data, or when the spec can be read two ways.
- Proposal: that split of simple and complex discrepancies is a reading of the
  maintainer's rule, not yet confirmed.
