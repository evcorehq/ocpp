# ADR 0019: DDD and CQRS in each version engine

- **Status:** Accepted
- **Date:** 2026-12-20

## Context

The maintainer set the architecture on 2026-12-20: "Full DDD and CQRS". The
engine must apply the spec's rules in one place and serve reads without loading
the write model.

## Decision

Each version engine is a bounded context: 1.6, 2.0.1 and 2.1 share no model. The
ubiquitous language is the spec's own words.

- Domain packages import only the primitive libraries. They know no SQL, no
  gRPC, no queue and no websocket.
- Repositories are ports. Domain events feed the Events API.
- Write side: the station's messages and the Command API load an aggregate,
  apply the spec rules, and save it with its events through the outbox.
- Read side: the Data API and the Administration lists read from read models
  built from those events.

Proposal: the aggregates are the station, named in each spec's words (Charge
Point in 1.6, Charging Station in 2.x), and the transaction.

Proposal: CQRS here is not event sourcing. State is stored as tables, and the
events go out through the outbox.

## Consequences

- Each version engine has the same layout: domain, ports, in-memory store,
  PostgreSQL adapter, gRPC servers.
- The outbox gives the Events API its at-least-once delivery.
