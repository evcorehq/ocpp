# grpc201/data

[![Go Reference](https://pkg.go.dev/badge/github.com/evcorehq/ocpp/grpc201/data.svg)](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc201/data)

Package `data` serves the Data API of OCPP 2.0.1: the last known state of a
Charging Station. It only reads, and it asks no station.

| RPC | Answer |
| --- | --- |
| `GetChargingStation` | The last boot, the status of each connector and the newest meter values of each EVSE |
| `GetTransaction` | One transaction with its events |
| `ListTransactions` | The transactions of a Charging Station, the newest first |
| `ListVariables` | Its device model |

```go
pb.RegisterDataServiceServer(server, data.NewServer(reader))
```

`Reader` is the one port. `memstore` of
[ocpp201](https://github.com/evcorehq/ocpp201) implements it in memory, and
`Store201` of [`postgres`](../../postgres) on PostgreSQL.

For changes as they happen, use the Events API, package [`events`](../events).

[Back to ocpp](../../README.md)
