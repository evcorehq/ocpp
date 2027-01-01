# ocpp

[![CI](https://github.com/evcorehq/ocpp/actions/workflows/ci.yml/badge.svg)](https://github.com/evcorehq/ocpp/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/evcorehq/ocpp.svg)](https://pkg.go.dev/github.com/evcorehq/ocpp)
[![Go version](https://img.shields.io/github/go-mod/go-version/evcorehq/ocpp?logo=go)](#requirements)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

`ocpp` composes the evcore OCPP engine: the core program, its settings,
the station registry and the database migrations.

OCPP is a protocol of the [Open Charge Alliance](https://openchargealliance.org/)
(OCA). EVcore is an independent project: the OCA does not make, sponsor or certify
it.

> **Status:** in development, before v1.0.0. The API can change in any
> commit. Other repositories pin this module by commit until v1.0.0. To run
> the engine, use a [release](https://github.com/evcorehq/ocpp/releases).
> [CHANGELOG.md](CHANGELOG.md) lists each change.

## Overview

`ocpp` is the core of a pure OCPP engine for the CSMS side, for OCPP 1.6,
2.0.1 and 2.1. It is not a CSMS: a CSMS is built on top of it, through its
APIs. The engine has two parts: the gateway, which holds the station sockets, and
this core, which composes the OCPP pieces. A small install runs both in the
program `ocpp`. A large install runs them as two programs, joined by a queue
server, so a restart of the core disconnects no station.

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
| Serve the gateway contract over the queue port | Serve a websocket itself: [ocppgateway](https://github.com/evcorehq/ocppgateway) does, with [ocppws](https://github.com/evcorehq/ocppws) |
| Pick the version engine by subprotocol | Parse a message: [ocpp16](https://github.com/evcorehq/ocpp16), [ocpp201](https://github.com/evcorehq/ocpp201) and [ocpp21](https://github.com/evcorehq/ocpp21) do |
| Serve the Administration API | Track a pending CALL: [ocppcore](https://github.com/evcorehq/ocppcore) does |

[docs/design.md](docs/design.md) describes the whole engine, and
[docs/adr/](docs/adr/README.md) holds its decisions.

`ocpp` is one piece of the evcore OCPP engine. Every piece can be used
alone, by any project.

## Requirements

- Go 1.26 or later.
- PostgreSQL 16 or later, to run the core.

## Quick start

One compose file starts the core, a
[gateway](https://github.com/evcorehq/ocppgateway), the queue between them
(Valkey) and PostgreSQL:

```sh
export OCPP_API_TOKEN="$(openssl rand -hex 32)"
docker compose up --build --detach --wait
curl -X POST localhost:8080/v1/stations \
    -H "Authorization: Bearer $OCPP_API_TOKEN" -d '{"stationId":"CP001"}'
```

The station then connects to `ws://<host>:9000/CP001`. Without a CSMS the core
gives the fallback answers of the spec: a BootNotification gets `Pending`. For a
full demo, add [tcsms](https://github.com/evcorehq/tcsms),
which accepts it:

```sh
docker compose -f compose.yaml -f compose.demo.yaml up --build
```

Add `-f compose.telemetry.yaml` to see the traces, metrics and logs in Grafana on
<http://localhost:3000>: see [docs/telemetry.md](docs/telemetry.md).

The database and the queue keep their data in volumes. `docker compose down -v`
deletes them.

On Kubernetes, the Helm chart installs the same parts:

```sh
helm install ocpp oci://ghcr.io/evcorehq/charts/ocpp
```

[docs/install.md](docs/install.md) shows how to use your own database and
queue, how to add [ocpp-proxy](https://github.com/evcorehq/ocpp-proxy), and how
to use the engine for a CSMS, a test bench or an energy management system.

## Linux packages

Each [release](https://github.com/evcorehq/ocpp/releases) has the package
`evcore-ocpp`, as `.deb` and `.rpm` files. One install gives a running engine:

```sh
# Debian 13, Ubuntu 24.04
sudo apt install ./evcore-ocpp_*_linux_amd64.deb

# Red Hat, Rocky, Alma. Version 9 has PostgreSQL 16 as a module:
sudo dnf module enable postgresql:16
sudo dnf install ./evcore-ocpp_*_linux_amd64.rpm
```

`apt` and `dnf` also install PostgreSQL from your distribution. On a host that
has PostgreSQL 16 or later, `sudo dpkg -i evcore-ocpp_*_linux_amd64.deb` is enough
too. The install creates the database `ocpp`, makes a random API token and starts
the service `ocpp`, which is the core and the gateway. Create a station, and it
can connect to `ws://<host>:9000/CP001`:

```sh
token="$(sudo sed -n 's/^OCPP_API_TOKEN="\(.*\)"/\1/p' /etc/ocpp/ocpp.env)"
curl -X POST localhost:8080/v1/stations \
    -H "Authorization: Bearer $token" -d '{"stationId":"CP001"}'
```

Every setting is in `/etc/ocpp/ocpp.env`, with a comment. After a change, run
`sudo ocpp-ctl reconfigure`: it applies the settings and keeps the data. An upgrade
keeps this file. It only adds `OCPP_QUEUE_URL` to settings that do not have it.

| To | Do |
| --- | --- |
| Change a setting | Edit `/etc/ocpp/ocpp.env`, then `sudo ocpp-ctl reconfigure` |
| Use a database on another host | Set `OCPP_DATABASE_URL`, then `sudo ocpp-ctl reconfigure`. To install without PostgreSQL, add `--no-install-recommends` to `apt`, or `--setopt=install_weak_deps=False` to `dnf` |
| Keep the stations connected while the core restarts | Install Valkey and set `OCPP_QUEUE_URL`, then `sudo ocpp-ctl reconfigure`. It starts the services `ocpp-gateway` and `ocpp-queue` too. See [Small and large](docs/install.md#small-and-large) |
| See if the engine runs | `sudo ocpp-ctl status` |
| Stop, start or restart it | `sudo ocpp-ctl stop`, `start` or `restart` |
| Follow the log | `sudo ocpp-ctl tail` |
| Open the API to other hosts | Set `OCPP_API_LISTEN_ADDRESS` and the two `OCPP_API_TLS_` files. The API listens on `127.0.0.1:8080` until then |
| Upgrade | Install the new package. It keeps the settings and the data, and restarts the services that run, so the stations connect again |
| Remove | `sudo apt remove evcore-ocpp` or `sudo dnf remove evcore-ocpp`. The settings stay; `sudo apt purge evcore-ocpp` deletes them. The database always stays |

The package `evcore-ocpp-server` has no files. It makes PostgreSQL a hard
dependency, for a host that must have its own.

`evcore-ocpp` takes the place of the package `ocpp` of v0.11.1 and earlier, with
its settings and data. Do not purge the old package after that: its purge deletes
`/etc/ocpp`.

A release also has archives with both programs for Linux, macOS and Windows,
and the images `ghcr.io/evcorehq/ocpp` and `ghcr.io/evcorehq/ocpp-gateway`.
cosign signs `checksums.txt`:

```sh
cosign verify-blob checksums.txt --bundle checksums.txt.sigstore.json \
    --certificate-identity-regexp '^https://github.com/evcorehq/ocpp/' \
    --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

[ADR 0035](docs/adr/0035-linux-packages.md),
[ADR 0046](docs/adr/0046-two-linux-packages.md) and
[ADR 0052](docs/adr/0052-one-install-runs-the-engine.md) explain the choices.

## Usage

The core program reads its settings from environment variables. The required
ones are the database URL, the queue URL and the API token. On start it runs
its migrations. Then it takes the gateway contract from the queue, and runs the
engines of OCPP 1.6, 2.0.1 and 2.1. On `:8080` it serves the Administration,
Command, Data and Events APIs and the gRPC health service. With the queue URL
`memory://` it also runs the gateway, so the stations connect to it on `:9000`.
With the address of a Redis or Valkey server, the gateway is a program of its
own.

```sh
go install github.com/evcorehq/ocpp/cmd/ocpp@latest
export OCPP_API_TOKEN="$(openssl rand -hex 32)"
OCPP_DATABASE_URL=postgres://ocpp@localhost:5432/ocpp \
    OCPP_QUEUE_URL=memory:// ocpp
```

The queue server needs `appendonly yes` and `maxmemory-policy noeviction`, so
that it loses no message when it starts again or when its memory is full.

Or with the container image, built from the `Dockerfile`:

```sh
docker build -t ocpp .
docker run --stop-timeout 20 -e OCPP_API_TOKEN -e OCPP_QUEUE_URL=redis://queue:6379/0 \
    -e OCPP_DATABASE_URL=postgres://ocpp@db:5432/ocpp ocpp
```

The core ends its work when it stops, which can take 13 seconds. Docker kills a
container after 10 seconds, so give it more with `--stop-timeout`.

`ocpp healthcheck` exits 0 when the core on the same host serves. The image
has no shell, so its `HEALTHCHECK` runs it.

The core keeps all its state in PostgreSQL: the station registry, the
connection and the OCPP-J session of each station, what each station reported,
its transactions and, in OCPP 2.0.1 and 2.1, its device model. So a core that
restarts still knows its stations, can send them a command at once, and can
stop a transaction that another core started. A CSMS that follows the Events
API goes on after the last event it handled, and one that wants the last known
state reads it from the Data API.

A station must exist before it can connect. The CSMS creates it with
`CreateStation` of the
[Administration API](https://pkg.go.dev/github.com/evcorehq/ocppapi/admin), on
security profile 0, 1, 2 or 3. OCPP 2.0.1 and 2.1 need profile 1, 2 or 3: the
core refuses a station on profile 0 with HTTP 401. For a lab, the setting
`OCPP_ALLOW_SECURITY_PROFILE_0=true` lets it connect.

For profiles 1 and 2 the answer holds the password of the station, once: the
core keeps only a salted hash. The gateway refuses an unknown station with
HTTP 404, and a wrong password or another security profile with 401. A
ChangeConfiguration.req of `AuthorizationKey` or `SecurityProfile` changes the
password or the profile when the station accepts it (OCPP 1.6 Security
Whitepaper, A01 and A05).

The password that the core makes works for a station of any version. The answer
has it twice: `authorization_key` is the 20 bytes in hexadecimal digits, the
form of OCPP 1.6, and `basic_auth_password` is the same bytes as a text, the
form of OCPP 2.0.1 and 2.1. To choose the password, give one of the two fields.
The text has 16 to 64 characters. A SetVariablesRequest
of `SecurityCtrlr.BasicAuthPassword` changes it, and a
SetNetworkProfileRequest with a higher `securityProfile` changes the profile
(OCPP 2.0.1 Part 2, A01 and A05). In OCPP 2.1 the SetNetworkProfileRequest can
also hold a `basicAuthPassword`, which the core accepts from then on next to the
old one, until the station connects with it (B09.FR.18).

For profile 3 the station has a certificate in place of a password. The gateway
needs `OCPP_STATION_CA_FILE` with the CAs of the stations, and
`OCPP_STATION_CRL_FILE` with the certificate revocation list of each one: it
refuses a certificate that its CA revoked, or for which it has no current list
(A00.FR.705). [docs/certificates.md](docs/certificates.md#profile-3) shows how to
make both. `CreateStation` or
`SetCertificateSubject` gives the serial number of the station and the name of
the organization that owns it. The core refuses with HTTP 401 a certificate
whose commonName is not that serial number or whose organizationName is not
that name (A00.FR.404 and A00.FR.405). An OCPP 2.0.1 or 2.1 station that sends
another `serialNumber` in its BootNotificationRequest gets the CALLERROR
`SecurityError`, and the core closes its connection (Part 2, B01.FR.11 and
B01.FR.12).

The same address serves the APIs in three forms:

- gRPC, for the services of [ocppapi](https://github.com/evcorehq/ocppapi).
- REST, under `/v1/`. The OpenAPI 3.1 document is at `/openapi.json`. The
  [website of ocppapi](https://evcorehq.github.io/ocppapi/) shows it.
- [MCP](https://modelcontextprotocol.io), at `/mcp`, so that an AI agent can
  operate the engine. Each operation of the Administration, Command and Data
  APIs is one tool.

One API serves the stations of every OCPP version. A command has the form of OCPP
2.1. The engine knows the version of the station from its connection, and sends
the message of that version:

```sh
curl -X POST localhost:8080/v1/stations/CP001/commands/Reset \
    -H "Authorization: Bearer $token" -d '{"type":"OnIdle"}'
```

The answer holds the CALL and the CALLRESULT as they went over the wire. The
engine refuses a command, a field or a value that the version of the station does
not have. For example, OCPP 1.6 has no `OnIdle`: use `Soft` or `Hard` there.
[ADR 0044](docs/adr/0044-one-api-for-every-version.md) has the rules.

Every request needs the token of `OCPP_API_TOKEN`, except the gRPC health check:

```sh
auth="Authorization: Bearer $OCPP_API_TOKEN"
curl -H "$auth" -X POST localhost:8080/v1/stations -d '{"stationId":"CP001"}'
curl -H "$auth" localhost:8080/v1/stations/CP001/state
curl -H "$auth" -X POST localhost:8080/v1/stations/CP001/commands/Reset \
    -d '{"type":"Soft"}'
```

The engine starts with one operator, `default`, and a self-hosted engine needs no
other. [Several operators](#several-operators) can also share one engine.

The station offers its versions as websocket subprotocols, and the core takes
the first one that it serves. An OCPP 2.0.1 or 2.1 identity has at most 48
characters and no colon (Part 4 section 3.1.1): the core refuses a station that
breaks this rule with HTTP 404.

The core sends no command to an OCPP 2.0.1 or 2.1 station that it answered
Rejected (Part 2, B03.FR.03), and starts or stops no transaction while the
answer is Pending (B02.FR.05). Such a command fails with
`FAILED_PRECONDITION`.

Set `OCPP_API_TLS_CERT_FILE` and `OCPP_API_TLS_KEY_FILE` to serve the API with
TLS. Without them the token crosses the network in clear text, so the core logs
a warning: keep `:8080` on this host or on a private network
([ADR 0034](docs/adr/0034-api-token-over-tls.md)).

[docs/design.md](docs/design.md#settings) lists every setting.

### Several operators

One engine can serve several operators, the companies that run the stations.
Two operators can use the same station identity, because each one has its own
subdomain ([ADR 0040](docs/adr/0040-operators.md)). Create an operator with the
token of `OCPP_API_TOKEN`:

```sh
curl -H "$auth" -X POST localhost:8080/v1/operators \
    -d '{"name":"Energía Sur","deciderAddress":"csms.example.org:9090"}'
```

```json
{
  "operator": {
    "operatorId": "5c0b8a52-9a0e-4c0e-8f6e-2f7d3f0c1b1a",
    "name": "Energía Sur",
    "slug": "energia-sur",
    "deciderAddress": "csms.example.org:9090"
  },
  "apiToken": "…"
}
```

- **The slug** is the form of the name that is valid in a host name. With
  `OCPP_STATION_DOMAIN=example.com` in the gateway, the stations connect to
  `wss://energia-sur.example.com/CP001`. The slug never changes. Give a `slug`
  in the request to choose another one.
- **The token** is in this answer only: the core keeps its hash. The CSMS of the
  operator sends it with every request, and gets only the stations, events and
  commands of its operator. `POST /v1/operators/{operatorId}/token` makes a new
  one.
- **The Decider** is the one of the operator's CSMS. Without it, the stations get
  the fallback answers of the spec.
- **The certificate.** Each subdomain needs one of its own, because the spec
  refuses wildcards. It names the operator of the CSMS as its organizationName
  (A00.FR.509), so one from Let's Encrypt does not work.
  [Make it with a CA of your own](docs/certificates.md), and put it in the
  folder `OCPP_TLS_CERT_DIR` of the gateway. You also make the DNS record.

An operator has no limits yet, so a busy one can slow down the others. The link
to the Decider has no TLS: keep it on a private network.

## Packages

| Package | What it holds |
| --- | --- |
| [`cmd/ocpp`](cmd/ocpp) | The core program: reads the settings, runs the migrations, composes the gateway link, the engines of OCPP 1.6, 2.0.1 and 2.1 and the API services (Administration, Command, Data and Events) |
| [`admin`](admin) | The Administration API: the stations that may connect, their password and their security profile, and the operators |
| [`apiserver`](apiserver) | Serves gRPC services on one address as gRPC, REST and MCP, and finds the operator behind each API token |
| [`operator`](operator) | The operators: their slug, their API token, the `Store` port and an in-memory store |
| [`settings`](settings) | The core settings, read from `OCPP_*` environment variables |
| [`migrations`](migrations) | The SQL migrations of the shared data model of every OCPP version, and `Up`, which applies them |
| [`postgres`](postgres) | The store ports of the core on PostgreSQL: the operators, the station registry, the connections, the OCPP-J sessions, and the state and events of OCPP 1.6, 2.0.1 and 2.1 |
| [`session`](session) | Runs the OCPP-J sessions of the stations, for every OCPP version, with the rules of [ocppcore](https://github.com/evcorehq/ocppcore): loads and saves the session, orders the work of each station and gives each answer to its caller. It imports no database ([ADR 0042](docs/adr/0042-spec-rules-in-ocppcore.md)) |
| [`grpcapi/command`](grpcapi/command), [`grpcapi/events`](grpcapi/events) and [`grpcapi/data`](grpcapi/data) | The servers of the Command, Events and Data APIs, for the stations of every OCPP version ([ADR 0044](docs/adr/0044-one-api-for-every-version.md)) |
| `data`, `events` and `decider`, under [`grpc16`](grpc16), [`grpc201`](grpc201) and [`grpc21`](grpc21) | The gRPC side of each OCPP version: the proto form of its read models and events, and the client of the Decider of the CSMS. They import no database ([ADR 0042](docs/adr/0042-spec-rules-in-ocppcore.md)) |
| [`link`](link) | The core side of the gateway contract: answers Connect after the check of the registry, picks the version engine by subprotocol, passes frames to the operator of the station, lets the newest connection win, ends the connections of a gone gateway node |

## Examples without a database

[`examples/csms16`](examples/csms16) and [`examples/csms201`](examples/csms201)
are each a whole CSMS in one process, for one OCPP version, without a gateway
and without a database:

```sh
go run github.com/evcorehq/ocpp/examples/csms16@latest
```

A station connects to `ws://localhost:9000/<identity>`. The examples accept each
station and each idTag, and check no password: use them only for a test on a
closed network. To start your own, copy the folder and put your business answers
in `decider.go`.

## Dependencies

The standard library comes first. This module uses only these outside
modules:

| Module | Why |
| --- | --- |
| [github.com/jackc/pgx/v5](https://github.com/jackc/pgx) | The PostgreSQL driver, used only through `database/sql` (ADR 0020). Only `cmd/ocpp`, `internal/dbtelemetry`, `internal/migrate` and tests import it. |
| [github.com/golang-migrate/migrate/v4](https://github.com/golang-migrate/migrate) | Runs the SQL migrations on start ([ADR 0031](docs/adr/0031-golang-migrate.md)). The standard library has no migration tool; this one replaced 400 lines of our own, and its command line tool repairs a failed migration. It adds one more module, `jackc/pgerrcode`. Only `internal/migrate` imports it. |
| [github.com/evcorehq/ocppapi](https://github.com/evcorehq/ocppapi) | The gateway contract and the API protos, with their generated Go code (ADR 0011, ADR 0014). It brings in [google.golang.org/protobuf](https://pkg.go.dev/google.golang.org/protobuf). |
| [github.com/evcorehq/ocpp16](https://github.com/evcorehq/ocpp16) | The OCPP 1.6 engine: its message handling, state, credentials and store ports, with [ocpp16j](https://github.com/evcorehq/ocpp16j) for the CALL type of the Command API. Only `cmd/ocpp`, `grpc16`, `grpcapi/command`, `postgres` and `examples` import them. |
| [github.com/evcorehq/ocpp201](https://github.com/evcorehq/ocpp201) | The OCPP 2.0.1 engine: the same packages as `ocpp16` for OCPP 2.0.1, with [ocpp201j](https://github.com/evcorehq/ocpp201j) for the CALL type and the identity of the station. |
| [github.com/evcorehq/ocpp21](https://github.com/evcorehq/ocpp21) | The OCPP 2.1 engine: the same packages for OCPP 2.1, with [ocpp21j](https://github.com/evcorehq/ocpp21j) for the CALL type and the identity of the station. |
| [github.com/evcorehq/ocppcore](https://github.com/evcorehq/ocppcore) | The OCPP rules of every version (`engine`), the station registry and the store ports, which `postgres` implements. Its package `storetest` checks the stores. |
| [github.com/evcorehq/ocppsecurity](https://github.com/evcorehq/ocppsecurity) | The passwords, their salted hash and the security profiles of the OCPP 1.6 Security Whitepaper. |
| [google.golang.org/grpc](https://pkg.go.dev/google.golang.org/grpc) | The API server, the Decider client and the health service (ADR 0014). |
| [github.com/grpc-ecosystem/grpc-gateway/v2](https://github.com/grpc-ecosystem/grpc-gateway) | The REST form of the gRPC services (ADR 0014). Only `apiserver` imports it. |
| [github.com/modelcontextprotocol/go-sdk](https://github.com/modelcontextprotocol/go-sdk) | The MCP server, for every version of the protocol ([ADR 0032](docs/adr/0032-mcp-go-sdk.md)). Only `apiserver` imports it. |
| [golang.org/x/text](https://pkg.go.dev/golang.org/x/text) | Takes the accents off a letter, for the slug of an operator ([ADR 0040](docs/adr/0040-operators.md)). The standard library cannot decompose a character. Only `operator` imports it. |
| [go.opentelemetry.io/otel](https://github.com/open-telemetry/opentelemetry-go) | The OpenTelemetry API: traces and metrics ([ADR 0037](docs/adr/0037-opentelemetry.md)). The SDK comes in through package `telemetry` of the gateway. Tests also read OTLP with `go.opentelemetry.io/proto/otlp`. |
| [github.com/evcorehq/ocppqueue](https://github.com/evcorehq/ocppqueue) | The queue port and its drivers (ADR 0043). Its driver for Redis and Valkey brings in [go-redis](https://github.com/redis/go-redis). |
| [github.com/evcorehq/ocppgateway](https://github.com/evcorehq/ocppgateway) | The packages `telemetry` and `traceparent` for OpenTelemetry, which the core and the gateway share ([ADR 0037](docs/adr/0037-opentelemetry.md)). `cmd/ocpp` also imports the gateway itself, for a small install ([ADR 0049](docs/adr/0049-small-install-in-one-program.md)). The `tool` line of `go.mod` pins the gateway program that the release packages hold ([ADR 0035](docs/adr/0035-linux-packages.md)). |
| [github.com/evcorehq/ocppws](https://github.com/evcorehq/ocppws) | The WebSocket, used only under `examples`. |
| [github.com/coder/websocket](https://github.com/coder/websocket) | The simulated station in the tests of `cmd/ocpp` and of the examples, and in `scripts/station`. |
| [github.com/evcorehq/testkit](https://github.com/evcorehq/testkit) | Tests only: `testdb` gives each integration test its own PostgreSQL 16 database, in a container started with [testcontainers-go](https://github.com/testcontainers/testcontainers-go) ([ADR 0029](docs/adr/0029-testcontainers-for-integration-tests.md)). |

## Migrations

The core applies its SQL migrations when it starts, with
[golang-migrate](https://github.com/golang-migrate/migrate). The files are in
[`migrations`](migrations), and the version table is `migration_ocpp`.

A database made before the change to golang-migrate has the table
`schema_migration`. The core cannot use it: delete the database and create
an empty one.

When a migration fails or the core is killed while one runs, the version
table marks that version as `dirty` and the core refuses to start. To repair
it:

1. Check whether the change of that version is in the database. PostgreSQL
   rolls a failed migration back, so normally it is not.
2. Set the version with the `migrate` command: the version before the failed
   one if the change is not there, or the failed version if it is. When
   the failed version is 1 and its change is not there, use `force -- -1`.

   ```sh
   migrate -path migrations \
     -database 'pgx5://ocpp@localhost:5432/ocpp?x-migrations-table=migration_ocpp' \
     force 2
   ```

   The [command](https://github.com/golang-migrate/migrate/tree/master/cmd/migrate)
   needs the build tag `pgx5`, or use `postgres://` with a release binary.

3. Start the core again.

## Tests

[docs/testing.md](docs/testing.md) is the testing policy: the test levels,
what a change owes, and how to run each level. Unit tests are `*_test.go`,
functional tests `*_functional_test.go`, integration tests
`*_integration_test.go`; each file's build constraint matches its name.
Integration tests run on PostgreSQL 16 in a container, so they need
Docker; without it, a plain `go test ./...` skips them.

```sh
make check          # Lint, unit, functional and integration tests, build
make test-coverage  # Every level under -race, each package held to its floor
```

[AGENTS.md](AGENTS.md) lists every `make` target.

## Documentation

- [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp): the API
  reference and the runnable examples.
- [docs/](docs/README.md): design notes, the testing policy and
  architecture decision records.
- [AGENTS.md](AGENTS.md): the commands and rules for people and coding
  agents who change this repository.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). By opening a pull request you accept
the [Contributor License Agreement](CLA.md).

## License

[MIT](LICENSE), copyright Alexis Sánchez.
