# Architecture decision records

Each record holds one decision of the engine as a whole.
[ADR 0001](0001-record-architecture-decisions.md) explains the format.
[docs/design.md](../design.md) shows how the decisions fit together.

| ADR                                                  | Title                                                           | Status   | Date       |
| ---------------------------------------------------- | --------------------------------------------------------------- | -------- | ---------- |
| [0001](0001-record-architecture-decisions.md)        | Record architecture decisions                                   | Accepted | 2026-12-20 |
| [0002](0002-pure-ocpp-engine.md)                     | A pure OCPP engine for the CSMS side                            | Accepted | 2026-12-01 |
| [0003](0003-three-versions-16-first.md)              | Three OCPP versions, 1.6 first                                  | Accepted | 2026-12-19 |
| [0004](0004-standalone-service.md)                   | A standalone service, plug and play                             | Accepted | 2026-12-02 |
| [0005](0005-spec-first.md)                           | Spec first, EVerest second, CitrineOS as the behaviour baseline | Accepted | 2026-12-01 |
| [0006](0006-reusable-pieces.md)                      | Reusable pieces, one repository each                            | Accepted | 2026-12-20 |
| [0007](0007-ocppcore-session-mechanics.md)           | ocppcore holds the shared session mechanics                     | Accepted | 2026-12-20 |
| [0008](0008-ocppj-ws-transport-only.md)              | ocppj-ws is only the transport layer                            | Accepted | 2026-12-20 |
| [0009](0009-gateway-apart-from-core.md)              | The gateway always runs apart from the core                     | Accepted | 2026-12-20 |
| [0010](0010-pure-go-core-replaceable-transport.md)   | A pure Go core with a replaceable transport                     | Accepted | 2026-12-19 |
| [0011](0011-gateway-contract-over-queue.md)          | The gateway contract travels over a queue port                  | Accepted | 2026-12-20 |
| [0012](0012-stateless-core.md)                       | A stateless core                                                | Accepted | 2026-12-20 |
| [0013](0013-duplicate-connection-newest-wins.md)     | Duplicate connection: the newest wins                           | Accepted | 2026-12-19 |
| [0014](0014-apis-in-proto.md)                        | APIs defined in proto: gRPC and REST                            | Accepted | 2026-12-19 |
| [0015](0015-command-api-per-version.md)              | A Command API per version                                       | Superseded by 0044 | 2026-12-19 |
| [0016](0016-decider-is-a-csms-service.md)            | The Decider is a service the CSMS implements                    | Accepted | 2026-12-19 |
| [0017](0017-decider-fallback-per-message.md)         | Decider fallback per message                                    | Accepted | 2026-12-20 |
| [0018](0018-postgresql-and-in-memory-store.md)       | PostgreSQL 19 and an in-memory store                            | Accepted | 2026-12-20 |
| [0019](0019-ddd-and-cqrs.md)                         | DDD and CQRS in each version engine                             | Accepted | 2026-12-20 |
| [0020](0020-sqlc-and-migrations.md)                  | sqlc, no ORM, migrations on start                               | Accepted | 2026-12-20 |
| [0021](0021-standard-library-first.md)               | Standard library first                                          | Accepted | 2026-12-20 |
| [0022](0022-closed-settings-list.md)                 | A closed list of settings                                       | Accepted | 2026-12-20 |
| [0023](0023-test-first-toward-certification.md)      | Test first, toward certification                                | Accepted | 2026-12-20 |
| [0024](0024-ai-first.md)                             | AI first: agents can build and operate the engine               | Accepted | 2026-12-20 |
| [0025](0025-licence-and-releases.md)                 | Licence and releases                                            | Accepted | 2026-12-19 |
| [0026](0026-governing-design.md)                     | The 2026-12-01 design governs the engine                        | Accepted | 2026-12-19 |
| [0027](0027-shared-data-model.md)                    | One shared data model, owned by the core                        | Accepted | 2026-12-20 |
| [0028](0028-gateway-node-id-setting.md)              | The gateway node id setting                                     | Accepted | 2026-12-20 |
| [0029](0029-testcontainers-for-integration-tests.md) | testcontainers-go for integration tests                         | Accepted | 2026-12-20 |
| [0030](0030-gateway-link-recovery-and-contract.md)   | The gateway link: contract, queue and recovery                  | Proposal | 2026-12-21 |
| [0031](0031-golang-migrate.md)                        | golang-migrate runs the migrations                              | Accepted | 2026-12-25 |
| [0032](0032-mcp-go-sdk.md)                            | The official Go SDK serves MCP                                  | Accepted | 2026-12-25 |
| [0033](0033-soft-delete-of-stations.md)               | Deleting a station keeps an anonymous history                   | Accepted | 2026-12-25 |
| [0034](0034-api-token-over-tls.md)                    | An API token over TLS proves who the CSMS is                    | Accepted | 2026-12-25 |
| [0035](0035-linux-packages.md)                       | One Linux package holds the core and the gateway                | Accepted | 2026-12-25 |
| [0036](0036-report-refused-calls.md)                 | The core reports each CALL that it refuses                      | Accepted | 2026-12-25 |
| [0037](0037-opentelemetry.md)                         | OpenTelemetry carries traces, metrics and logs                  | Accepted | 2026-12-25 |
| [0038](0038-payloads-in-traces.md)                    | A setting adds payloads to the traces, without secrets          | Accepted | 2026-12-25 |
| [0039](0039-unsigned-release-tags.md)                 | Release tags need no signature for now                          | Superseded by 0041 | 2026-12-26 |
| [0040](0040-operators.md)                             | One engine can serve several operators                          | Accepted | 2026-12-26 |
| [0041](0041-signed-release-tags.md)                   | Release tags are signed again                                   | Accepted | 2026-12-26 |
| [0042](0042-spec-rules-in-ocppcore.md)                | The spec goes in ocppcore, everything else here                 | Accepted | 2026-12-28 |
| [0043](0043-queue-drivers.md)                         | The queue is a small port with drivers                          | Accepted | 2026-12-28 |
| [0044](0044-one-api-for-every-version.md)            | One API for every OCPP version                                  | Accepted | 2026-12-29 |
| [0045](0045-postgresql-16-or-later.md)               | PostgreSQL 16 or later                                          | Accepted | 2027-01-01 |
| [0046](0046-two-linux-packages.md)                   | Two Linux packages: ocpp and ocpp-server                        | Accepted | 2027-01-01 |
| [0047](0047-security-profiles-of-ocpp-2.md)          | The security profiles of OCPP 2.0.1 and 2.1                     | Accepted | 2027-01-01 |
| [0048](0048-a-slow-decider-loses-calls.md)           | A slow Decider loses calls                                      | Accepted | 2027-01-01 |
| [0049](0049-small-install-in-one-program.md)         | A small install joins the gateway and the core in one program   | Accepted | 2027-01-01 |
| [0050](0050-a-stop-needs-no-decider.md)              | A stop of OCPP 1.6 needs no Decider                             | Accepted | 2027-01-01 |
| [0051](0051-second-station-address.md)               | A second address, so one gateway serves ws and wss              | Accepted | 2027-01-01 |
| [0052](0052-one-install-runs-the-engine.md)          | The install of the package ocpp runs the engine                 | Accepted | 2027-01-01 |
| [0053](0053-package-evcore-ocpp.md)                  | The Linux package is evcore-ocpp, and ocpp-ctl controls it      | Accepted | 2027-01-02 |
