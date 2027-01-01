# 0022. A closed list of settings

- Status: Accepted
- Date: 2026-12-20
- Changed by: [0043](0043-queue-drivers.md): the gateway
  needs no database URL, and both programs need the queue URL

## Context

Convention over configuration is a principle of the engine. It cannot be checked
without a complete list of settings. Settings that change protocol behaviour
would also break "spec first".

## Decision

The engine has a closed list of settings. Each one changes infrastructure, never
protocol behaviour. [docs/design.md](../design.md) holds the table with each
environment variable, and is the single source for the names.

| Setting                              | Program | Required |
| ------------------------------------ | ------- | -------- |
| Database URL                         | Both    | Yes      |
| Queue URL                            | Both    | No       |
| API listener address                 | Core    | No       |
| Decider address                      | Core    | No       |
| Station listener address             | Gateway | No       |
| TLS certificate and key              | Gateway | No       |
| Trusted CA certificates for stations | Gateway | No       |
| Log level and telemetry endpoint     | Both    | No       |

Values that the spec leaves to the CSMS are not settings. The heartbeat interval
and the retry interval of BootNotification come from the Decider's answer. The
engine's own timings are fixed values, each documented with its source.

## Consequences

- A new setting needs a new ADR. [ADR 0028](0028-gateway-node-id-setting.md)
  adds the gateway node id, and [ADR 0034](0034-api-token-over-tls.md) the API
  token with the certificate and key of the API.
  [ADR 0038](0038-payloads-in-traces.md) adds the switch for payloads in the
  traces, and [ADR 0040](0040-operators.md) the domain of the stations and the
  folder with a certificate for each host name.
  [ADR 0047](0047-security-profiles-of-ocpp-2.md) adds the switch for security
  profile 0 in labs. It is the one setting that lets the engine leave the spec,
  and it is off by default. [ADR 0051](0051-second-station-address.md) adds a
  second address of the gateway, for wss.
- No special case exists for one charger model.
- The environment variables share the prefix `OCPP_`.
