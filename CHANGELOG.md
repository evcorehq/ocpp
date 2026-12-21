# Changelog

All notable changes to this project are listed in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
with the section names of Conventional Changelog. The project follows
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Features

- Add the core program `cmd/ocpp`: it reads the settings, runs the
  migrations and waits for a signal to stop. Add its `Dockerfile`.
- Add package `settings`: the core settings from the `OCPP_*` environment
  variables, with `ErrMissing` and `ErrInvalid`.
- Add package `migrate`: `Read` and `Run` apply plain SQL migrations of
  each named source (`Source.Name`), each in a transaction, under an
  advisory lock, and record them in the table `schema_migration`. `Run` fails with
  `ErrUnknownVersion` or `ErrChangedMigration` when the record does not
  match the source.
- Add package `migrations` with the first migration of the core:
  `station`, keyed by the identity in lower case.
- Add package `registry`: `Station`, the `Store` port, `ErrUnknownStation`
  and the in-memory store `Memory`. Identities compare without regard to
  case.

### Build System

- Add bats tests of the release scripts (`scripts/*.bats`, from the shared
  template), the `make test-scripts` target and the CI job "Script tests",
  which the required checks now include.
- Add the shared tooling of the evcore Go repositories: CI (lint, tests with
  the race detector, API diff), Makefile, release script, docs layout,
  AGENTS.md and the license files.
- Restore the Dependency Review workflow: it checks the dependencies a pull
  request adds or changes, now that the dependency graph is on.
- Dependabot also checks the base images in the `Dockerfile` every Monday at
  12:00 UTC.
- Adopt the testing policy in [docs/testing.md](docs/testing.md): each test
  file has one level (unit, functional or integration) set by its name and
  build constraint. The PostgreSQL tests become integration tests on
  PostgreSQL 19 in Testcontainers, through `testdb` of
  `github.com/evcorehq/testkit` (ADR 0029), each on its own database; the
  `postgres` build tag, `make test-postgres` and the "PostgreSQL 19 tests"
  CI job are gone. CI runs every level under `-race` and holds each package
  to 70% coverage (`cmd/*` 50%). New `make` targets: `check`, `test-unit`,
  `test-functional`, `test-integration`, `test-coverage-html`,
  `lint-levels`; `make test-all` is gone. New `migrations.Up`, the function
  the core and the tests migrate with. The tooling template follows.
  ([#9](https://github.com/evcorehq/ocpp/pull/9))

### Documentation

- Add the engine design (`docs/design.md`) and its architecture decision
  records 0001 to 0028 (`docs/adr/`). ADR 0027 (one shared data model for
  every OCPP version, owned by the core) and ADR 0028 (setting
  `OCPP_GATEWAY_ID`) are accepted. The default API address is `:8080`, and
  the station address of the gateway is `:9000`. OCPP 1.6 station identities
  compare without regard to case, as in OCPP 2.0.1 and 2.1.
- Add ADR 0030, the gateway link, as a Proposal: the changes to the gateway
  contract, the recovery rules while the core or the queue is away, the node
  heartbeat, the queue semantics, the gateway shutdown and the mapping to
  ocppj-ws. `docs/design.md` follows it.
- ADR 0030: Frame carries `received_at`, the time the gateway read the
  frame. The core uses it as the time of receipt (OCPP 1.6 section 6.47) and
  as the receive time of events, so a frame replayed after a core restart
  keeps its real time.
