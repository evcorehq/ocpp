# grpc16/data

[![Go Reference](https://pkg.go.dev/badge/github.com/evcorehq/ocpp/grpc16/data.svg)](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/data)

Package `data` serves the Data API of OCPP 1.6: the last known state of a Charge
Point. It only reads, and it asks no station.

| RPC | Answer |
| --- | --- |
| `GetChargePoint` | The last boot, and the last status and meter value of each connector |
| `GetTransaction` | One transaction with its meter values |
| `ListTransactions` | The transactions of a Charge Point, the newest first |

```go
pb.RegisterDataServiceServer(server, data.NewServer(reader))
```

`Reader` is the one port. `memstore` of
[ocpp16](https://github.com/evcorehq/ocpp16) implements it in memory, and
`Store16` of [`postgres`](../../postgres) on PostgreSQL.

For changes as they happen, use the Events API, package [`events`](../events).

[Back to ocpp](../../README.md)
