# 0037. OpenTelemetry carries traces, metrics and logs

- Status: Accepted
- Date: 2026-12-25

## Context

A message crosses two programs, a queue and a database, and often the CSMS. The
engine cannot show that path today:

- `OCPP_TELEMETRY_ENDPOINT` is in the closed list of settings
  ([ADR 0022](0022-closed-settings-list.md)). Both programs read it, and nothing
  uses it.
- When the CSMS does not answer the Decider in time, some messages get a
  fallback ([ADR 0017](0017-decider-fallback-per-message.md)). The operator
  then sees `Pending`, and no reason.
- No log line says that a station connected, was refused or closed.

[ADR 0021](0021-standard-library-first.md) asks for an ADR before a module from
outside the standard library comes in. The standard library has no traces, no
metrics to export and no OTLP client.

## Decision

Alexis Sánchez decided on 2026-12-25 that the core and the gateway track
everything they do with [OpenTelemetry](https://opentelemetry.io/): traces,
metrics and logs.

### Where it lives

- Only the two programs, the gateway relay and the core side of the gateway
  link record telemetry. The primitive libraries, ocppcore, ocppj-ws and the
  version engines do not change: they return errors, and their callers see the
  rest through the ports.
- Package `telemetry` of ocpp-gateway sets up OpenTelemetry for both programs.
  It is the only package that imports the SDK and the exporters. The core
  imports it, as it imports the queue
  ([ADR 0030](0030-gateway-link-recovery-and-contract.md) section 7).
- Other packages use only the OpenTelemetry API, which does nothing until a
  program sets it up.

### Traces

- Each message is one trace. A connection is not: it can stay open for weeks.
- `traceparent` (W3C Trace Context) in GatewayMessage and CoreMessage carries
  the trace through every queue backend. An empty or invalid value starts a new
  trace.
- The core continues the trace of the CSMS that calls an API, and sends its own
  trace to the Decider. The gateway ignores a `traceparent` of a station: a
  station is not trusted.
- OCPP has no field for a trace. So the answer of a station to a command is a
  new trace, with a link to the span of the command.
- A query that polls the queue gives metrics and no span, because it runs all
  the time without a message.

### Metrics

Metrics cover connections, frames, messages, the wait in the queue, SQL
queries, API requests, Decider calls and the Go runtime. A metric never carries
a station id, because each id would create a new time series.

### Logs

Logs stay JSON on standard error, through log/slog. Each line written for a
message has its `trace_id` and `span_id`, also without a collector. With a
collector, the same lines go there too.

### What never goes into telemetry

[ADR 0038](0038-payloads-in-traces.md) adds a setting for payloads and query
arguments in the traces. Without it, this list holds.

- Payloads, idTags, meter values and configuration values.
- Passwords, tokens, the Authorization header and certificates.
- The arguments of a query. A failed query shows its SQLSTATE only.
- The value that broke a rule. A log line names the field and the rule.

### Settings

This decision adds no setting. `OCPP_TELEMETRY_ENDPOINT` is the base URL of an
OTLP/HTTP collector, for example `http://localhost:4318`. Empty: nothing is
sent.

The SDK also reads its own `OTEL_*` environment variables. The programs override
the endpoint, the headers and the sampler, so the list of ADR 0022 stays
closed. Every trace is recorded: only its end shows whether it failed, so
sampling belongs in the collector. So does the login to a commercial backend.

## Alternatives

- OpenTelemetry for traces only. Metrics and logs would need other tools.
- The standard library only, with an id in each log line. It gives no timings
  and no view across programs.
- The ready-made modules otelgrpc and otelsql. They are not v1, and the two
  small pieces that the engine needs are shorter than their settings.

## Consequences

- New modules in both programs: the OpenTelemetry API, SDK and OTLP/HTTP
  exporters. The trace part alone adds 1.4 MB to the core and 6.2 MB to the
  gateway.
- The log exporter, the slog bridge and the Go runtime metrics are not v1. A
  change in their API touches package `telemetry` only.
- A collector that is away never slows a station: the programs send in the
  background and drop what does not fit in the buffer. A stop waits at most 1.5
  seconds for the last data.
- Telemetry holds station ids. When the CSMS deletes a station, the engine
  makes its own history anonymous
  ([ADR 0033](0033-soft-delete-of-stations.md)), but it cannot reach what the
  collector already has. The operator sets the retention there.
- The link between a command and its answer needs the core instance that sent
  the command. With more instances, `message_id` still joins the two.
