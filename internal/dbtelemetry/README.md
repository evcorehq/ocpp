# dbtelemetry

Package `dbtelemetry` records the work of the database with OpenTelemetry: a
span and a duration for each query, and the connections of the pool. `cmd/ocpp`
puts it on the pgx driver when `OCPP_TELEMETRY_ENDPOINT` is set.

A span has the name of the sqlc query. Its arguments show only when the operator
turns on `OCPP_TELEMETRY_PAYLOADS`, and [`mask`](../mask) hides the secrets.

[docs/telemetry.md](../../docs/telemetry.md) lists what an operator sees.

[Back to ocpp](../../README.md)
