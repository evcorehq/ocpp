# 0031. golang-migrate runs the migrations

- Status: Accepted
- Date: 2026-12-25

## Context

[ADR 0020](0020-sqlc-and-migrations.md) ran the migrations with a small runner
of our own and ruled out a migration library. That runner grew to 400 lines, and
the reference CSMS kept a copy of it. The gateway had no runner. Its ADR 0002
proposed a repository only for the runner.

[ADR 0021](0021-standard-library-first.md) asks for an ADR before a module from
outside the standard library comes in. The standard library has no migration
tool.

## Decision

Alexis Sánchez decided on 2026-12-25 that
[golang-migrate](https://github.com/golang-migrate/migrate) runs the
migrations.

- The files stay plain SQL named `NNNN_name.up.sql`, embedded in the binary and
  run on start. sqlc reads the same files.
- Each set of migrations has its own version table, because each numbers its
  files from 1: `migration_ocpp` for the core and `migration_queue` for the
  queue of ocpp-gateway. The core runs both.
- Only `internal/migrate` imports golang-migrate. It works on a database handle
  of its own, because golang-migrate closes the handle it gets.
- No down migrations. A change is undone with a new migration.

## Consequences

- The runner is a known tool with a command line program, and we maintain less
  code. Two modules join the core binary: golang-migrate and
  `jackc/pgerrcode`.
- golang-migrate records only the last version, and marks it as dirty while a
  migration runs. After a failed or interrupted migration the core refuses to
  start until an operator checks the database and sets the version (README,
  "Migrations"). The old runner tried again on the next start.
- golang-migrate does not notice a gap, a renamed file or a file with a wrong
  name. A test in `migrations` compares the files with a fixed list.
- There is no carry-over from the old table `schema_migration`. The core has no
  release yet, so a database made by the old runner is deleted and created
  again.
