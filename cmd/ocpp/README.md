# ocpp

```sh
go install github.com/evcorehq/ocpp/cmd/ocpp@latest
```

Command ocpp is the core program of the evcore OCPP engine.

It reads its settings from environment variables (package settings;
docs/design.md lists them all) and runs the database migrations. Then it takes
the gateway contract from the queue, a Redis or Valkey server ([ADR
0043](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0043-queue-drivers.md)).
Behind it, it runs the engines of OCPP 1.6, 2.0.1 and 2.1, and serves the
Administration service, the Command, Data and Events services of each version
and the gRPC health service on the API address. Each operator of the engine has
its own engines, stores and Decider ([ADR
0040](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0040-operators.md)).
The same address serves these APIs as REST and as MCP tools (package apiserver).
It opens no websocket. It stops on SIGINT or SIGTERM.

The required settings are the database URL, the queue URL and the token of the
APIs ([ADR
0034](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0034-api-token-over-tls.md)):

```text
export OCPP_API_TOKEN="$(openssl rand -hex 32)"
OCPP_DATABASE_URL=postgres://ocpp@localhost:5432/ocpp \
  OCPP_QUEUE_URL=redis://localhost:6379/0 ocpp
```

A client sends the same token.

"ocpp healthcheck" asks the health service of a running core whether it serves,
and exits 0 when it does. A container image without a shell uses it as its
health check.

This package is part of [`ocpp`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
