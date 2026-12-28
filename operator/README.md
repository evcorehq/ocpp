# operator

[![Go Reference](https://pkg.go.dev/badge/github.com/evcorehq/ocpp/operator.svg)](https://pkg.go.dev/github.com/evcorehq/ocpp/operator)

Package `operator` holds the operators: the companies whose stations share one
engine. A self-hosted engine has one, `default`, and needs no other.

| An operator has | For |
| --- | --- |
| An ID | The rows of its stations in the database |
| A `Slug` | Its subdomain: `wss://<slug>.<domain>/<station>`. It never changes |
| An API token | Selects the operator in every API. The store keeps only its `TokenHash` |
| A Decider address | Its own CSMS |

```go
slug, err := operator.NewSlug("Energía Sur") // energia-sur
token := operator.NewToken()                 // show it once
hash := operator.HashToken(token)            // store it
```

`Memory` is the `Store` in memory, and [`postgres`](../postgres) has the one on
PostgreSQL. Both pass the same tests, in
[`internal/testutil`](../internal/testutil).

[ADR 0040](../docs/adr/0040-operators.md) explains the design, and
[`admin`](../admin) serves the operators as an API.

[Back to ocpp](../README.md)
