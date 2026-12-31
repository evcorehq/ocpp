# 0038. A setting adds payloads to the traces, without secrets

- Status: Accepted
- Date: 2026-12-25

## Context

[ADR 0037](0037-opentelemetry.md) keeps every payload out of the telemetry. That
is safe, but an operator who looks for a fault in one message must then find the
message elsewhere.

A payload can hold personal data: an idTag names a driver. It can also hold a
secret. OCPP 1.6 changes the password of a station with ChangeConfiguration, and
OCPP 2.0.1 with SetVariables or SetNetworkProfile. Anyone who reads such a trace
could connect as that station.

## Decision

Alexis Sánchez decided on 2026-12-25 that the telemetry can hold payloads,
idTags and SQL arguments, behind a setting that is off by default, and that
passwords, tokens and keys are masked. The idToken of the type KeyCode is a
secret too, the PIN of a driver: the CSMS "SHALL NOT show the IdToken in any
logging" (OCPP 2.0.1 and 2.1 Part 2, C04.FR.04).

- `OCPP_TELEMETRY_PAYLOADS=true` turns it on, for the core. Any value but
  `true`, `false` or empty stops the start. This ADR adds the setting to the
  closed list of [ADR 0022](0022-closed-settings-list.md).
- The gateway has no such setting: it does not read OCPP messages.
- The spans of the core then hold the payload of each CALL and its answer, the
  request and the answer of each API and Decider call, and the arguments of each
  query.
- Metrics and logs never hold a payload.
- When it is on, the core logs a warning at the start.

Secrets show as `***`:

- a field whose name tells of a secret, such as `basicAuthPassword`;
- the value next to the name of a secret, such as the key `AuthorizationKey` of
  OCPP 1.6 or the variable `BasicAuthPassword` of OCPP 2.0.1 and 2.1;
- the user and the password of a URL, and its signed parameters;
- a private key in PEM.

The mask fails closed. Data that is not JSON shows its size only. A query that
names a column with a secret, or has the name of a secret as an argument, shows
no argument at all.

## Alternatives

- Payloads always on. Each installation would send personal data to its
  collector without a choice.
- Passwords in clear text. A trace would be enough to connect as a station.
- Masking in the collector. The secret would already have left the engine, and
  each operator would have to know every field.

## Consequences

- With the setting on, the traces hold personal data. The operator limits who
  reads them and how long the collector keeps them. Deleting a station does not
  reach them ([ADR 0033](0033-soft-delete-of-stations.md)).
- The mask knows a secret by its name. A secret under a name that does not tell,
  such as free text in a DataTransfer, is shown.
- A new message field with a secret must have a name that the mask knows.
  Package `internal/mask` holds the list.
- A payload is cut at 16 KiB.
- An event stream shows no payload: its events come from messages that have
  their own spans.
