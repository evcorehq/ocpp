# ADR 0027: One PostgreSQL schema per version engine

- **Status:** Proposed
- **Date:** 2026-12-20

## Context

Three version engines and the core share one database, because the database URL
is the only required setting ([ADR 0004](0004-standalone-service.md)). Each
version engine owns its tables and its migrations
([ADR 0020](0020-sqlc-and-migrations.md)). Their table names could clash, for
example two tables named `transaction`.

## Decision

Proposal: each version engine keeps its tables in its own PostgreSQL schema,
named after its module: `ocpp16`, `ocpp201`, `ocpp21`. The core keeps its own
tables (station registry, migration record, queue) in a schema `ocpp`.

- Table names use the spec's words.
- Migrations are numbered plain SQL files, `0001_<name>.up.sql`, embedded
  through `embed.FS`.
- The migration runner applies each schema's migrations in its own sequence.

## Consequences

- Three engines share one database with no name clash, and an embedder that runs
  one engine gets one schema.
- A query never crosses schemas. The core links a station to its version through
  the station registry only.
- Not decided by the maintainer yet. If rejected, the fallback is a table name
  prefix per version.
