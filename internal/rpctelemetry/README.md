# rpctelemetry

Package `rpctelemetry` records gRPC calls with OpenTelemetry: a span and a
duration for each. [`apiserver`](../../apiserver) uses the server side, and the
Decider client of `cmd/ocpp` the client side. So a trace goes from the CSMS
through the engine to the station and back.

- The server goes on with the trace of a client only when it trusts the client,
  which means that its token is good.
- A span never holds the text of an error, because a driver can put data in it.
- A span holds the request and the answer only when the operator asks for it,
  with the secrets [masked](../mask).

[Back to ocpp](../../README.md)
