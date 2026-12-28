# cmd/ocpp

Command `ocpp` is the core of the engine. This folder is composition only: it
reads the settings, builds the parts of the other packages and connects them. It
holds no rule of OCPP.

```sh
OCPP_DATABASE_URL=postgres://ocpp@localhost:5432/ocpp \
    OCPP_QUEUE_URL=redis://localhost:6379/0 \
    OCPP_API_TOKEN="$(openssl rand -hex 32)" go run ./cmd/ocpp
```

[docs/install.md](../../docs/install.md) starts it with all that it needs.
[docs/design.md](../../docs/design.md#settings) lists the settings.

## How it starts

1. `main.go` reads the settings, opens the database and the queue, and runs the
   migrations.
2. `core.go` builds the API server, the gateway link and the watch over the
   gateway nodes, and runs them until SIGINT or SIGTERM.
3. `operators.go` builds the engines, the stores and the services of an operator
   when it is first needed.

The core ends when one of its parts ends. The service manager starts it again,
and the gateway keeps the stations connected in the meantime.

## Files

| File | What it holds |
| --- | --- |
| `main.go` | The start and the stop of the program |
| `core.go` | The parts that all operators share |
| `operators.go` | The parts of one operator |
| `engine.go` | What the three OCPP versions share: from the link to the session, and the commands of the CSMS |
| `engine16.go`, `engine201.go`, `engine21.go` | The stores and the services of one version |
| `messages.go`, `payloads.go`, `refusals.go`, `telemetry.go` | The traces, the metrics and the log of the messages |
| `healthcheck.go` | `ocpp healthcheck` |

## Tests

The `*_functional_test.go` files run the whole core on stores and a queue in
memory. The `*_integration_test.go` files run it on PostgreSQL, and
`instances_integration_test.go` runs two cores on one Redis and on one Valkey.

[Back to ocpp](../../README.md)
