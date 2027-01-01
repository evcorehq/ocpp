# 0018. PostgreSQL 19 and an in-memory store

- Status: Accepted
- Date: 2026-12-20
- Changed by: [0043](0043-queue-drivers.md): PostgreSQL is
  only the store, not the queue;
  [0045](0045-postgresql-16-or-later.md): PostgreSQL 16 or later

## Context

D8 (2026-12-19) chose PostgreSQL plus an in-memory store. On 2026-12-20 the
version was fixed and the database also became the default queue.

## Decision

- PostgreSQL 19 or later is the only supported database. CI runs against 19.
- Each version engine also has an in-memory store, for tests and for projects
  that embed it.
- The database also carries the queue between gateway and core, unless a queue
  URL is set ([ADR 0011](0011-gateway-contract-over-queue.md)).

## Consequences

- The engine does not use the two features pulled from PostgreSQL 19: property
  graph queries and turning checksums on without a restart.
- The PostgreSQL adapters of the shared data model live in evcorehq/ocpp
  ([ADR 0027](0027-shared-data-model.md)), so an embedder of a version engine
  that uses the in-memory store does not import a driver.
