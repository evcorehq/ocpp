# ocpp

[![CI](https://github.com/evcorehq/ocpp/actions/workflows/ci.yml/badge.svg)](https://github.com/evcorehq/ocpp/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/evcorehq/ocpp.svg)](https://pkg.go.dev/github.com/evcorehq/ocpp)
[![Go version](https://img.shields.io/github/go-mod/go-version/evcorehq/ocpp?logo=go)](#requirements)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

`ocpp` composes the evcore OCPP engine: the core program, its settings,
the station registry and the migration runner.

> **Status:** in development, before v1.0.0. The API can change in any
> commit. Other repositories pin this module by commit until v1.0.0.
> [CHANGELOG.md](CHANGELOG.md) lists each change.

## Overview

`ocpp` is the core of a pure OCPP engine for the CSMS side, for OCPP 1.6,
2.0.1 and 2.1. It is not a CSMS: a CSMS is built on top of it, through its
APIs. The engine runs as two programs: the gateway, which holds the station
sockets, and this core, which composes the OCPP pieces.

The core is composition only. It reads the settings, runs the database
migrations, keeps the station registry, serves the gateway contract and the
Administration API, and picks the version engine for each station by the
websocket subprotocol. It knows no OCPP message name: each version engine
does.

| It does | It never does, and who does |
| --- | --- |
| Read the closed list of settings | Change protocol behaviour by a setting |
| Run the embedded SQL migrations on start | Hold session state in memory: it lives in PostgreSQL |
| Keep the station registry: identity, credentials, version | Store idTags or answer a business question: the CSMS does, through the Decider |
| Serve the gateway contract over the queue port | Open a websocket: [ocpp-gateway](https://github.com/evcorehq/ocpp-gateway) does, with [ocppj-ws](https://github.com/evcorehq/ocppj-ws) |
| Pick the version engine by subprotocol | Parse a message: [ocpp16](https://github.com/evcorehq/ocpp16), [ocpp201](https://github.com/evcorehq/ocpp201) and [ocpp21](https://github.com/evcorehq/ocpp21) do |
| Serve the Administration API | Track a pending CALL: [ocppcore](https://github.com/evcorehq/ocppcore) does |

[docs/design.md](docs/design.md) describes the whole engine, and
[docs/adr/](docs/adr/README.md) holds its decisions.

`ocpp` is one piece of the evcore OCPP engine. Every piece can be used
alone, by any project.

## Requirements

- Go 1.26 or later.
- PostgreSQL 19 or later, to run the core.

## Usage

The core program reads its settings from environment variables. The only
required one is the database URL. On start it runs the migrations, then
waits; later milestones add the gateway contract and the API servers.

```sh
go install github.com/evcorehq/ocpp/cmd/ocpp@latest
OCPP_DATABASE_URL=postgres://ocpp@localhost:5432/ocpp ocpp
```

Or with the container image, built from the `Dockerfile`:

```sh
docker build -t ocpp .
docker run -e OCPP_DATABASE_URL=postgres://ocpp@db:5432/ocpp ocpp
```

[docs/design.md](docs/design.md#settings) lists every setting.

## Packages

| Package | What it holds |
| --- | --- |
| [`cmd/ocpp`](cmd/ocpp) | The core program: reads the settings, runs the migrations |
| [`settings`](settings) | The core settings, read from `OCPP_*` environment variables |
| [`migrate`](migrate) | The migration runner: plain SQL files, one PostgreSQL schema per piece, an advisory lock |
| [`migrations`](migrations) | The SQL migrations of the core's own tables (schema `ocpp`) |
| [`registry`](registry) | The station registry: the `Store` port and an in-memory store |

## Dependencies

The standard library comes first. This module uses only these outside
modules:

| Module | Why |
| --- | --- |
| [github.com/jackc/pgx/v5](https://github.com/jackc/pgx) | The PostgreSQL driver, used only through `database/sql` (ADR 0020). Only `cmd/ocpp` imports it. |

## Documentation

- [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp): the API
  reference and the runnable examples.
- [docs/](docs/README.md): design notes and architecture decision records.
- [AGENTS.md](AGENTS.md): the commands and rules for people and coding
  agents who change this repository.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). By opening a pull request you accept
the [Contributor License Agreement](CLA.md).

## License

[MIT](LICENSE), copyright Alexis Sánchez.
