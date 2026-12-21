# 0029. testcontainers-go for integration tests

- Status: Accepted
- Date: 2026-12-20

## Context

[ADR 0021](0021-standard-library-first.md) lets a module from outside the
standard library in only with an ADR. The testing policy
([docs/testing.md](../testing.md)) proves every rule that PostgreSQL
enforces against PostgreSQL 19: migrations, constraints, advisory locks,
sqlc queries. Until now these tests carried the `postgres` build tag, read
`OCPP_DATABASE_URL`, and shared one database that CI started as a service:
a plain `go test ./...` left them out, they cleaned up after each other by
hand, and a developer had to start PostgreSQL first.

Alexis Sánchez decided on 2026-12-20 that integration tests start
PostgreSQL 19 with testcontainers-go, through
`github.com/evcorehq/testkit/testdb`.

## Decision

Integration tests (`*_integration_test.go`) get their database from
`testdb.Pool(t)`. `testdb` starts one PostgreSQL 19 container per test
package with
[testcontainers-go](https://github.com/testcontainers/testcontainers-go),
migrates a template database with `migrations.Up`, the function the core
runs on start, and gives each test its own clone of the template, dropped
when the test ends.

- testcontainers-go is the one third-party test dependency allowed. It
  comes in only through `github.com/evcorehq/testkit`, a first-party module,
  and only in test files; no package of the engine imports it.
- `depguard` allows `github.com/evcorehq/testkit`. Tests still use
  `testing` only: no assertion or mocking library.
- The `postgres` build tag, the `OCPP_DATABASE_URL` test setting, the
  `make test-postgres` target and the "PostgreSQL 19 tests" CI job are
  removed.

## Consequences

- Plain `go test ./...` runs the integration tests wherever Docker runs,
  and skips them where it does not. `TESTDB_REQUIRE_DOCKER=1`, set by
  `make test-integration`, `make test-coverage` and CI, makes them fail
  instead.
- Tests never share rows, so they run in parallel.
- `go.mod` lists testkit and, as indirect requirements, testcontainers-go
  and its Docker client. They are compiled into test binaries only.
- The image tag lives in one place, the `Image` constant of `testdb`.
