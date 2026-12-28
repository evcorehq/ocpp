# grpc16/decider

[![Go Reference](https://pkg.go.dev/badge/github.com/evcorehq/ocpp/grpc16/decider.svg)](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/decider)

Package `decider` asks your software the questions that the spec leaves to the
business, for example whether an idTag may charge. `Client` implements the
`Decider` port of [ocpp16](https://github.com/evcorehq/ocpp16) with gRPC calls
to the `DeciderService` that you serve.

```go
client := decider.NewClient(connection, time.Now)
```

The client never invents an answer. It returns an error when the call fails,
when the time is over, or when the answer breaks the spec (`ErrInvalidAnswer`).
The engine then sends the fallback that the spec allows ([ADR
0017](../../docs/adr/0017-decider-fallback-per-message.md)).

It sets no deadline and tries nothing again. Give the context a deadline that is
shorter than the timeout of the Charge Point.

To write the other side, implement `DeciderServiceServer` of
[ocppapi](https://github.com/evcorehq/ocppapi/tree/main/ocpp16). The [reference
CSMS](https://github.com/evcorehq/reference-csms) is an example.

[Back to ocpp](../../README.md)
