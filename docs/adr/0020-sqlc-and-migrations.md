# 0020. sqlc, no ORM, migrations on start

- Status: Accepted; the migration runner is superseded by
  [0031](0031-golang-migrate.md)
- Date: 2026-12-20

## Context

An ORM hides the SQL that the engine runs, and adds a large dependency. Plug and
play needs migrations that run by themselves
([ADR 0004](0004-standalone-service.md)).

## Decision

- All SQL is written by hand in `.sql` files. sqlc generates the Go code. No
  ORM.
- evcorehq/ocpp keeps the queries and migrations of the shared data model of
  all versions ([ADR 0027](0027-shared-data-model.md)).
- Migrations are plain SQL files, embedded in the core binary and run on start
  by a small runner built on the standard library.
- pgx is the PostgreSQL driver, used behind database/sql.

## Consequences

- sqlc is a build tool, not a dependency. CI checks that the generated code is
  up to date.
- No migration library such as golang-migrate.
- Proposal: the runner records applied migrations in a table of its own, applies
  the rest in order, each in a transaction, and takes a PostgreSQL advisory lock
  so two core instances never migrate at once.
