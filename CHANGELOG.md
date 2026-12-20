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

- Add the shared tooling of the evcore Go repositories: CI (lint, tests with
  the race detector, API diff), Makefile, release script, docs layout,
  AGENTS.md and the license files.
- Restore the Dependency Review workflow: it checks the dependencies a pull
  request adds or changes, now that the dependency graph is on.
- Dependabot also checks the base images in the `Dockerfile` every Monday at
  12:00 UTC.

### Documentation

- Add the engine design (`docs/design.md`) and its architecture decision
  records 0001 to 0028 (`docs/adr/`). ADR 0027 (one shared data model for
  every OCPP version, owned by the core) and ADR 0028 (setting
  `OCPP_GATEWAY_ID`) are accepted. The default API address is `:8080`, and
  the station address of the gateway is `:9000`. OCPP 1.6 station identities
  compare without regard to case, as in OCPP 2.0.1 and 2.1.
