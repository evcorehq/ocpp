# ADR 0004: A standalone service, plug and play

- **Status:** Accepted
- **Date:** 2026-12-02

## Context

A CSMS team wants to run the engine, not to assemble it. The maintainer's words:
"this should be like plug and play, configure the database, and done". The same
code must serve from 2 to 1,000,000 chargers.

## Decision

- The engine is a standalone service, not a library to link (decided
  2026-12-01). Its pieces stay usable as libraries
  ([ADR 0006](0006-reusable-pieces.md)).
- Plug and play (decided 2026-12-02): one compose file starts the gateway and
  the core. The one required setting is the database URL. Migrations run on
  start. A full demo adds the reference CSMS.
- Scale (decided 2026-12-02): the same code runs from 2 to 1,000,000 chargers.
  Larger tiers add services by configuration, never by another build.

## Consequences

- The settings list is closed and short
  ([ADR 0022](0022-closed-settings-list.md)).
- Since the gateway runs apart from the core
  ([ADR 0009](0009-gateway-apart-from-core.md)), the install is two programs.
  One compose file keeps it plug and play.
- Tier sizes are targets until load tests confirm them.
