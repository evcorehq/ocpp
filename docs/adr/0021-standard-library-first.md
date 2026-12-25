# 0021. Standard library first

- Status: Accepted
- Date: 2026-12-20

## Context

Every dependency is code to audit, update and trust. The primitive libraries
depend on the standard library only. The engine follows the same rule where it
can.

## Decision

A module from outside the standard library comes in only when the standard
library has nothing for the job and a spec rule or a decision needs it. Each one
is listed in the repository README with its reason.

Allowed today:

- github.com/coder/websocket, in ocppj-ws only
  ([ADR 0008](0008-ocppj-ws-transport-only.md)).
- gRPC and protobuf ([ADR 0014](0014-apis-in-proto.md),
  [ADR 0016](0016-decider-is-a-csms-service.md)).
- grpc-gateway, for REST ([ADR 0014](0014-apis-in-proto.md)).
- pgx, behind database/sql ([ADR 0020](0020-sqlc-and-migrations.md)).
- golang-migrate, to run the migrations ([ADR 0031](0031-golang-migrate.md)).
- The official MCP SDK, to serve MCP ([ADR 0032](0032-mcp-go-sdk.md)).
- OpenTelemetry, for traces, metrics and logs ([ADR 0037](0037-opentelemetry.md)).
- A NATS or Kafka client, only inside its own queue adapter package
  ([ADR 0011](0011-gateway-contract-over-queue.md)).
- testcontainers-go, in test files only, through
  `github.com/evcorehq/testkit`
  ([ADR 0029](0029-testcontainers-for-integration-tests.md)).

## Consequences

- Logging is log/slog. TLS is crypto/tls. Tests use `testing` only, no assertion
  library.
- sqlc and buf are build tools, not dependencies.
- A new module needs a new ADR first.
