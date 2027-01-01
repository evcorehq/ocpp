# Design of the OCPP engine

This document describes the evcore OCPP engine: what it is, which pieces it is
made of, how they talk, and which rules hold them together. Each decision behind
it has its own record in [docs/adr](adr/README.md). Where a section states a
reading that is not decided yet, it says "Proposal".

## What the engine is

The engine is a pure OCPP engine for the CSMS side. It does what the spec says a
CSMS does at the protocol level, and nothing more. It is not a CSMS. A CSMS is
built on top of it, as a partner, in the same role as CitrineOS
([ADR 0002](adr/0002-pure-ocpp-engine.md)).

It supports OCPP 1.6, 2.0.1 and 2.1. OCPP 1.6 comes first, because all its
primitive libraries are released
([ADR 0003](adr/0003-three-versions-16-first.md)).

It runs as a standalone service, not as a library you link. One compose file
starts it, and the required settings are the URLs of the database and of the
queue, and the API token
([ADR 0004](adr/0004-standalone-service.md)).

## Principles

- **Pure OCPP.** The engine stores stations, their credentials and the protocol
  state each station reported. Users, tariffs, billing and authorization lists
  stay with the CSMS.
- **Spec first, strict.** Every behaviour cites its spec section. Where the spec
  is silent, EVerest (libocpp) is the second source
  ([ADR 0005](adr/0005-spec-first.md)). The engine holds no copy of a spec rule:
  each rule lives in the types, messages or OCPP-J library of its version.
- **Behave like the certified reference.** Where the spec leaves a choice open,
  the engine does what CitrineOS does. Where CitrineOS and the spec disagree,
  the spec wins and the difference is logged.
- **Educational.** Package, type and API names use the spec's words. Docs and
  examples teach the protocol.
- **Convention over configuration.** Settings change only infrastructure. No
  setting changes protocol behaviour. No special case exists for one charger
  model.
- **Minimal API.** Each API exposes what the spec defines, and nothing for
  convenience.
- **Report, do not decide.** Business answers come from the CSMS through the
  Decider. The engine never panics. Every fault is a returned error or an event.
- **Every piece reusable.** Every piece can be used alone, by anyone, in any
  other project ([ADR 0006](adr/0006-reusable-pieces.md)).

## Pieces

The engine is a set of pieces. Each piece is a Go module in its own repository,
with one job named in the spec's words.

| Piece                 | Repository                                                                | Job                                                                                                                                                   | Depends on                                         |
| --------------------- | ------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------- |
| OCPP-J session        | [evcorehq/ocppcore](https://github.com/evcorehq/ocppcore)                 | The OCPP rules of every version, without a database: the session of OCPP-J, the credentials, the station registry and the store ports                  | The three version engines, ocppsecurity            |
| OCPP-J over WebSocket | [evcorehq/ocppws](https://github.com/evcorehq/ocppws)                 | Only the transport layer: serves the WebSocket, reads the station identity, moves text frames                                                         | A websocket library                                |
| OCPP security         | [evcorehq/ocppsecurity](https://github.com/evcorehq/ocppsecurity)         | Security profiles 1 to 3: TLS policies, basic authentication, certificate identity                                                                    | The standard library                               |
| API contracts         | [evcorehq/ocppapi](https://github.com/evcorehq/ocppapi)                   | Protos and generated Go: Administration, Command, Events and Data APIs; Decider API of each version; gateway contract                               | gRPC and protobuf                                  |
| OCPP-J gateway        | [evcorehq/ocppgateway](https://github.com/evcorehq/ocppgateway)         | The program that holds the station sockets and moves raw text                                                                                         | ocppws, ocppapi, ocppsecurity                    |
| OCPP 1.6 engine       | [evcorehq/ocpp16](https://github.com/evcorehq/ocpp16)                     | The CSMS side of OCPP 1.6 as an embeddable library                                                                                                    | ocpp16types, ocpp16messages, ocpp16j               |
| OCPP 2.0.1 engine     | [evcorehq/ocpp201](https://github.com/evcorehq/ocpp201)                   | The same for OCPP 2.0.1                                                                                                                               | ocpp201types, ocpp201messages, ocpp201j            |
| OCPP 2.1 engine       | [evcorehq/ocpp21](https://github.com/evcorehq/ocpp21)                     | The same for OCPP 2.1                                                                                                                                 | ocpp21types, ocpp21messages, ocpp21j               |
| The core              | [evcorehq/ocpp](https://github.com/evcorehq/ocpp) (this repository)       | The binary, the settings, the sessions of the connections, the PostgreSQL stores, the gateway contract server, the Administration API server and the migrations | Every piece above, except ocppws       |
| tcsms                 | [evcorehq/tcsms](https://github.com/evcorehq/tcsms)                       | A small CSMS on top of the engine: Decider with a token table, token API, operator commands                                                           | ocppapi only                                       |
| Conformance kit       | [evcorehq/ocpp-conformance](https://github.com/evcorehq/ocpp-conformance) | The test rig, control adapters, recorded CitrineOS results, certification map, discrepancy log, draft PICS                                            | Octane, CitrineOS-Server                           |

A part that shares the dependencies and the release rhythm of its repository
stays there as a public, documented package. The package `session` in this
repository and the device model in ocpp201 are examples.

### Imports run one way

Imports run from the low pieces up to the two programs. No piece imports the
gateway or this repository. The program `ocpp` alone imports the gateway, for a
small install.

```mermaid
flowchart BT
  ocppcore --> ocpp16
  ocppcore --> ocpp201
  ocppcore --> ocpp21
  ocpp16 --> core["ocpp (core)"]
  ocpp201 --> core
  ocpp21 --> core
  ocppapi --> core
  ocppcore --> core
  ocppjws["ocppws"] --> gateway["ocpp-gateway"]
  ocppapi --> gateway
  gateway -- "small install" --> core
  ocppapi --> csms["tcsms"]
```

Each version engine also imports the types, messages and OCPP-J library of its
version. Until a piece reaches v1.0.0, the repositories pin each other by
commit.

### What each piece never does

| Piece            | Never does                                                                                                                                    |
| ---------------- | --------------------------------------------------------------------------------------------------------------------------------------------- |
| ocppws         | Parse an OCPP-J message, track a CALL, pick a version, decide whether a station may connect ([ADR 0008](adr/0008-ocppj-ws-transport-only.md)) |
| ocpp-gateway     | Understand OCPP. It moves raw text only ([ADR 0010](adr/0010-pure-go-core-replaceable-transport.md)).                                         |
| ocppcore         | Know a database, a queue, gRPC or a websocket ([ADR 0042](adr/0042-spec-rules-in-ocppcore.md))                                                |
| A version engine | Know SQL, gRPC, a queue or a websocket inside its domain packages                                                                             |
| The core         | Know a message name. It picks the version engine by the websocket subprotocol and passes raw frames.                                          |

## Two programs, joined by a queue

The gateway and the core are two programs
([ADR 0009](adr/0009-gateway-apart-from-core.md)). The Queue URL sets how they
run ([ADR 0049](adr/0049-small-install-in-one-program.md)):

| Install | Queue URL            | Programs                                     | For                     |
| ------- | -------------------- | -------------------------------------------- | ----------------------- |
| Small   | `memory://`          | One: `ocpp` runs the gateway too             | One host                |
| Large   | A Redis or Valkey    | One or more cores, and one or more gateways  | Clusters, no disconnect |

Both use the same contract over the same queue port, and no other part of the
code knows the size. In a small install, a restart of the program also closes
every station connection and loses the messages in the queue. The rest of this
section describes a large install.

|                  | Gateway                               | Core                                                           |
| ---------------- | ------------------------------------- | -------------------------------------------------------------- |
| Repository       | evcorehq/ocppgateway                 | evcorehq/ocpp                                                  |
| Holds            | The station sockets, through ocppws | The OCPP sessions, the version engines, the store and the APIs |
| Understands OCPP | No                                    | Yes                                                            |
| When it restarts | Its stations reconnect                | The stations keep their sockets                                |

```mermaid
flowchart LR
  station["Charging station"] -- "OCPP-J over WebSocket" --> gateway["ocpp-gateway"]
  gateway <-- "gateway contract" --> queue[["Queue: Redis or Valkey"]]
  queue <--> core["ocpp (core)"]
  core -- "Decider (gRPC)" --> csms["CSMS"]
  csms -- "Command, Data, Administration APIs" --> core
  core -- "Events API" --> csms
  core --- db[("PostgreSQL")]
```

### The gateway contract

The gateway and the core speak the gateway contract of the 2026-12-01 design. It
has eight messages. All but the heartbeat are keyed by operator and station id.
The protos live in ocppapi.

| Message       | From    | Meaning                                                                                                                                           |
| ------------- | ------- | ------------------------------------------------------------------------------------------------------------------------------------------------- |
| Connect       | Gateway | A station asks to connect. It carries the pre-upgrade facts: identity, offered subprotocols, TLS state, client certificate, Authorization header. |
| ConnectResult | Core    | Accept with a chosen subprotocol, or refuse.                                                                                                      |
| Frame         | Gateway | A text frame from the station, unread.                                                                                                            |
| Send          | Core    | A text frame for the station.                                                                                                                     |
| Closed        | Gateway | The socket closed, with the reason.                                                                                                               |
| Close         | Core    | Close the socket.                                                                                                                                 |
| FrameHandled  | Core    | The core is done with the frame that has this number.                                                                                             |
| NodeHeartbeat | Gateway | The gateway node runs. It sends one every 10 seconds.                                                                                             |

### The queue port

The contract travels over a queue port, in the repository
[ocppqueue](https://github.com/evcorehq/ocppqueue), with one driver for each
queue server ([ADR 0043](adr/0043-queue-drivers.md)). One driver is for
Redis and Valkey. Another keeps the queue in memory, for a small install. NATS
and RabbitMQ can follow. The Queue URL setting selects the driver, and the
gateway needs no database.

A driver has four operations: publish, receive, ack and release. It keeps the
messages of a station in order, hands out one of them at a time, and delivers at
least once. The rest is work of the two programs:

- **Commands.** A command goes on the queue with the key of its station. So it
  never overtakes the answer to a CALL that the core still handles. Any core
  instance takes it, and the answer goes back to the instance that waits.
- **Gateway nodes.** A node sends heartbeats, and the core keeps the last one in
  its database.
- **Frames that wait.** The gateway numbers the frames of a socket. The core
  confirms each one, so the gateway knows how many wait, and for how long.

Every GatewayMessage carries the slug of the operator, the station id, the
connection id, the gateway node id and the agreed subprotocol. So a core that
lost its link record for a station rebuilds it from any message, and no
re-announcement step exists. The newest connection is the latest Connect in the
station's queue order.

### Recovery

[ADR 0030](adr/0030-gateway-link-recovery-and-contract.md) fixes the rules and
the test of each case. The maintainer confirmed the recovery part on
2026-12-24.

| Case                                      | What happens                                                                                                                                   |
| ----------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------- |
| The core restarts                         | The sockets stay open. Frames wait in the queue, and the core takes them in order when it is back.                                             |
| The queue drops                           | The sockets stay open. The gateway holds frames in memory, in order, and publishes them when the queue is back.                                |
| The queue drops, seen from the core       | The core goes on and tries the queue again each second. It says so in the log.                                                                 |
| Either goes on too long                   | The gateway closes a station's socket with 1011 when its oldest untaken frame is 30 seconds old, or it has 2 MiB untaken.                      |
| The gateway restarts                      | Its stations reconnect. The node's new boot id tells the core to close the node's old links. A node silent for 30 seconds loses all its links. |
| A station connects while the core is away | The gateway refuses the upgrade with 503 after 10 seconds without ConnectResult, and at once when the queue does not work.                     |
| The gateway stops                         | It closes each socket with 1001 and sends Closed for each.                                                                                     |

A core that gets the signal to stop finishes the messages in work and the open
API requests, for up to 5 seconds. So a command still gets the answer of its
station. After that, it ends with `DEADLINE_EXCEEDED`: the station may have run
it.

The gateway sends no CALLERROR for a CALL left in flight: it moves raw text
only, so the station's own timeout and retry cover that CALL.

## A stateless core

The core holds no state in memory ([ADR 0012](adr/0012-stateless-core.md)).
Every core instance can handle any station. Adding or removing core instances
never touches a station's connection.

- The OCPP session state lives in PostgreSQL: the open CALL of each direction,
  the last message id, the station's version and its security profile.
- OCPP-J allows one CALL in flight per direction per station, and a CALLRESULT
  must reach the wire before the next CALL. One core instance serves a station
  at a time, so the order holds without memory.
- Delivery is at least once. The core checks the OCPP message id, so a repeated
  message is not applied twice.
- Only the gateway holds state: the sockets. A gateway node that leaves drains
  first. It stops taking new stations and closes its sockets a few at a time, so
  the stations reconnect elsewhere without a storm.
- Duplicate connection: when a station connects twice, the newest connection
  wins and the old one is closed
  ([ADR 0013](adr/0013-duplicate-connection-newest-wins.md)).

## Operators

An operator is a company that runs stations. One engine can serve several of
them, and two operators can use the same station identity
([ADR 0040](adr/0040-operators.md)).

| Part         | How it tells operators apart                                            |
| ------------ | ----------------------------------------------------------------------- |
| Station URL  | The subdomain is the slug of the operator: `wss://<slug>.<domain>/<id>` |
| APIs         | Each operator has its own API token, which selects the operator         |
| Decider      | Each operator can have its own address                                  |
| Database     | Every row of a station has the id of the operator                       |

The engine always has the operator with the slug `default`. It has the stations
of every other host name, the token `OCPP_API_TOKEN` and the Decider
`OCPP_DECIDER_ADDRESS`. A self-hosted engine needs no other operator and no extra
setting. Only the token of the default operator may create, change or delete
operators.

The version engines know no operators. The core makes one of each for every
operator, with the stores and the Decider of that operator.

## APIs for the CSMS

All APIs are defined in proto, in ocppapi, and served as gRPC and as REST
through grpc-gateway ([ADR 0014](adr/0014-apis-in-proto.md)).

| API            | Direction      | Scope                                                                                                                                |
| -------------- | -------------- | ------------------------------------------------------------------------------------------------------------------------------------ |
| Administration | CSMS to engine | Stations, their credentials and security profile, and the operators. Shared by all versions.                                          |
| Command        | CSMS to engine | Ask a station to do something. One API for every version ([ADR 0044](adr/0044-one-api-for-every-version.md)). |
| Events         | Engine to CSMS | What the stations reported, and each CALL that the engine refused, at least once, through the outbox. One stream for every version.               |
| Data           | CSMS to engine | Read models of the stored protocol state. One API for every version.                                                                           |
| Decider        | Engine to CSMS | Business answers: the CSMS implements it as a gRPC service ([ADR 0016](adr/0016-decider-is-a-csms-service.md)). One per version.     |

A command has the form of OCPP 2.1. The open connection of the station gives its
version, and the engine makes the message of that version. It refuses what the
version cannot express. An event and a read model keep the form of the version in
which the station sent them.

REST and MCP use the names and the values of the spec, for example `"OnIdle"`.

An MCP server exposes the Command, Data and Administration APIs as tools,
generated from the same protos ([ADR 0024](adr/0024-ai-first.md)).

One address serves the three forms. The first bytes of a connection tell gRPC
from HTTP/1.1:

| Form | Where                                            |
| ---- | ------------------------------------------------ |
| gRPC | Every service, over HTTP/2                       |
| REST | `/v1/`; the OpenAPI document is `/openapi.json`  |
| MCP  | `/mcp`, Streamable HTTP without sessions         |

Each request needs the API token, `Authorization: Bearer <token>`; only the gRPC
health check does not. The token selects the operator. A certificate turns on
TLS for the three forms ([ADR 0034](adr/0034-api-token-over-tls.md)).

Proposal: the server also refuses a request that a web page of another site
sends.

## The Decider and its fallback

The engine stores no idTags and has no built-in Decider. Business answers come
from the CSMS through the Decider. tcsms is one such CSMS, in its
own repository.

When the Decider does not answer in time, or no Decider address is set, the
engine sends the answer the spec defines for that message. Where the spec
defines none, it sends CALLERROR InternalError. It never invents a business
answer ([ADR 0017](adr/0017-decider-fallback-per-message.md), and [ADR
0050](adr/0050-a-stop-needs-no-decider.md) for the stop of OCPP 1.6).

| Message                                                         | What the engine sends                                           |
| --------------------------------------------------------------- | --------------------------------------------------------------- |
| BootNotification                                                | status Pending, with a retry interval                           |
| SignCertificate                                                 | status Rejected                                                 |
| GetCertificateChainStatus                                       | status Failed for each certificate                              |
| GetCertificateStatus                                            | status Failed                                                   |
| Get15118EVCertificate, and the 1.6 Plug and Charge DataTransfer | status Failed                                                   |
| TransactionEvent with idToken type NoAuthorization              | status Accepted                                                 |
| StopTransaction of OCPP 1.6                                     | A conf without idTagInfo. The engine stores the stop.           |
| Any other transaction message                                   | CALLERROR InternalError. The station retries, as the spec says. |
| DataTransfer, when no Decider is set                            | status UnknownVendorId                                          |
| Authorize, DataTransfer and every other message                 | CALLERROR InternalError                                         |

The Decider deadline stays below the station's message timeout. In 2.x the
station's MessageTimeout variable gives that limit, and the spec's guideline is
30 s.

## Certificate renewal

A station with security profile 3 renews its certificate while it is connected
(OCPP 1.6 Security Whitepaper, use cases A02 and A03). The engine is not a
Certificate Authority and holds no signing key: "The Central System SHOULD NOT
sign the certificate itself" (A02.FR.04). It passes the messages on:

```mermaid
sequenceDiagram
  participant S as Station
  participant E as Engine
  participant C as CSMS
  C->>E: ExtendedTriggerMessage (Command API)
  E->>S: ExtendedTriggerMessage.req(SignChargePointCertificate)
  S-->>E: ExtendedTriggerMessage.conf(Accepted)
  S->>E: SignCertificate.req(csr)
  E->>C: SignCertificate (Decider API)
  C-->>E: Accepted
  E-->>S: SignCertificate.conf(Accepted)
  Note over C: A Certificate Authority signs the csr
  C->>E: CertificateSigned (Command API)
  E->>S: CertificateSigned.req(certificateChain)
  S-->>E: CertificateSigned.conf(Accepted)
  S->>E: connects again with the new certificate
```

The new connection gets the same checks as every other one: the certificate must
be signed by the CA of the gateway, and hold the serial number and the
organization of the station. The engine keeps no Certificate Signing Request and
no certificate.

## Inside a version engine

Each version engine is a bounded context: 1.6, 2.0.1 and 2.1 share no model. The
ubiquitous language is the spec's own words
([ADR 0019](adr/0019-ddd-and-cqrs.md)).

- Domain packages import only the primitive libraries. They know no SQL, no
  gRPC, no queue and no websocket.
- Repositories are ports. Domain events feed the Events API.
- The write side takes the station's messages and the Command API, loads an
  aggregate, applies the spec rules and saves it with its events through the
  outbox.
- The read side serves the Data API and the Administration lists. Proposal: its
  read models are the tables that the write side saves with the events, because
  they already hold what the stations reported.
- CQRS here is not event sourcing. State is stored as tables.

Proposal: the aggregates are the station, named in each spec's words (Charge
Point in 1.6, Charging Station in 2.x), and the transaction.

## Storage

PostgreSQL 16 or later is the only supported database
([ADR 0045](adr/0045-postgresql-16-or-later.md)). Each version engine
also has an in-memory store, for tests and for projects that embed it.

All SQL is written by hand and the Go code is generated by sqlc. No ORM. The
core embeds the migrations and runs them on start with golang-migrate
([ADR 0020](adr/0020-sqlc-and-migrations.md),
[ADR 0031](adr/0031-golang-migrate.md)).

One data model serves every OCPP version
([ADR 0027](adr/0027-shared-data-model.md)). A station is one station, whatever
version it speaks. This repository owns the model: the tables, the migrations,
the queries and the PostgreSQL adapters. Each version engine keeps its store
port and its in-memory store, and the core implements every port on the shared
tables. All tables live in one PostgreSQL schema, with plain names and no
version prefix. Every table with the data of a station has the id of its
operator, and each store works for one operator.

| Table                     | What it holds                                                          |
| ------------------------- | ---------------------------------------------------------------------- |
| `operator`                | The operators: name, slug, Decider address and hash of the API token   |
| `station`                 | The station registry: password hashes, profiles, certificate subjects  |
| `station_connection`      | The last connection of each station: socket, gateway node, subprotocol |
| `station_session`         | The OCPP-J session: CALLs in flight and the outbox                     |
| `station_message_id`      | The message IDs taken on each connection                               |
| `station_state`           | The last boot and registration status of each station                  |
| `connector_status`        | The last status report of each connector                               |
| `connector_meter_value`   | The newest meter value of each connector outside a transaction         |
| `transaction`             | The transactions: start, answer and stop                               |
| `transaction_meter_value` | The meter values of each transaction                                   |
| `transaction_event`       | The Updated events of each OCPP 2.0.1 and 2.1 transaction              |
| `device_variable`         | The device model that each OCPP 2.0.1 and 2.1 station reported         |
| `event`                   | The outbox: the events of the Events API, in order                     |
| `gateway_node`            | The last heartbeat of each gateway node                                |

### Station credentials

The core keeps the password of a station only as a salted PBKDF2 hash. A new
password is in clear text in two places, each for a short time:

- The queue, in the Connect message of the station and in the
  ChangeConfiguration.req or SetVariablesRequest that carries it, until the
  message is handled. The queue server writes it to its disk, so protect the
  server and its files like the database.
- `station_session`, in the same request, until the station answers or its
  connection ends.

A new password or profile that was sent to the station is an open change. Until
the station answers, both passwords are right, because the answer can get lost.
A change of the profile ends when the station connects with the new profile: it
goes back to the old one when it cannot (Security Whitepaper, A05.FR.08). When
the core handles a Connect so late that the gateway can have refused it, after 5
of its 10 seconds, the change ends with the first frame of that connection ([ADR
0030](adr/0030-gateway-link-recovery-and-contract.md), section 4).

DeleteStation is a soft delete
([ADR 0033](adr/0033-soft-delete-of-stations.md)): the history of the station
stays, under a random pseudonym and without its personal data.

## Settings

Convention over configuration needs a closed list. These are all the settings
([ADR 0022](adr/0022-closed-settings-list.md)). Each one changes infrastructure,
never protocol behaviour, except `OCPP_ALLOW_SECURITY_PROFILE_0` ([ADR
0047](adr/0047-security-profiles-of-ocpp-2.md)). This table is the single source
for the names: every program reads its settings from these environment
variables.

| Setting                              | Environment variable          | Program | Required | Purpose                                                                                                                     |
| ------------------------------------ | ----------------------------- | ------- | -------- | --------------------------------------------------------------------------------------------------------------------------- |
| Database URL                         | `OCPP_DATABASE_URL`           | Core    | Yes      | PostgreSQL 16 or later. Migrations run on start.                                                                            |
| Queue URL                            | `OCPP_QUEUE_URL`              | Both    | Yes      | Redis or Valkey: `redis://`, `rediss://` (TLS) or `unix://` (a Unix socket). Both programs use the same server. Or `memory://`: `ocpp` runs the gateway too, and reads the gateway settings. |
| API listener address                 | `OCPP_API_LISTEN_ADDRESS`     | Core    | No       | gRPC, REST and MCP for the CSMS. Default: `:8080`.                                                                          |
| API token                            | `OCPP_API_TOKEN`              | Core    | Yes      | The secret that the CSMS sends with each request to the API. At least 32 visible ASCII characters.                          |
| API certificate                      | `OCPP_API_TLS_CERT_FILE`      | Core    | No       | With the key, turns on TLS for the API. Empty: no TLS, and a warning in the log.                                            |
| API key                              | `OCPP_API_TLS_KEY_FILE`       | Core    | No       | The key of the API certificate.                                                                                             |
| Decider address                      | `OCPP_DECIDER_ADDRESS`        | Core    | No       | The Decider service of the CSMS. Empty: the engine sends the spec fallback.                                                 |
| Security profile 0                   | `OCPP_ALLOW_SECURITY_PROFILE_0` | Core  | No       | Only for labs: `true` lets stations of OCPP 2.0.1 and 2.1 connect without security. Default: `false`.                       |
| Station listener address             | `OCPP_STATION_LISTEN_ADDRESS` | Gateway | No       | Where stations connect. Default: `:9000`.                                                                                   |
| Station listener address for wss     | `OCPP_STATION_TLS_LISTEN_ADDRESS` | Gateway | No   | A second address, only for wss; the other one is then ws. It needs the TLS certificate. Empty: one address.                 |
| TLS certificate                      | `OCPP_TLS_CERT_FILE`          | Gateway | No       | With the key, turns on wss, for security profiles 2 and 3.                                                                  |
| TLS key                              | `OCPP_TLS_KEY_FILE`           | Gateway | No       | The key of the TLS certificate.                                                                                             |
| TLS certificates by host name        | `OCPP_TLS_CERT_DIR`           | Gateway | No       | Folder with `<host name>.crt` and `<host name>.key` for each further host name. It needs the TLS certificate.               |
| Station domain                       | `OCPP_STATION_DOMAIN`         | Gateway | No       | Domain whose subdomains are the operators. Empty: every station belongs to the default operator.                            |
| Trusted CA certificates for stations | `OCPP_STATION_CA_FILE`        | Gateway | No       | Turns on security profile 3 (client certificates). The file may hold more than one CA, for migrations.                      |
| Revocation lists of these CAs        | `OCPP_STATION_CRL_FILE`       | Gateway | With the CAs | The gateway refuses a station certificate that its CA revoked, or whose CA has no current list (A00.FR.705).                |
| Gateway node id                      | `OCPP_GATEWAY_ID`             | Gateway | No       | The name of this gateway node on the queue, sent as `gateway_id` in every gateway contract message. Default: the host name. |
| Log level                            | `OCPP_LOG_LEVEL`              | Both    | No       | Operations only.                                                                                                            |
| Telemetry endpoint                   | `OCPP_TELEMETRY_ENDPOINT`     | Both    | No       | OTLP/HTTP collector for traces, metrics and logs, for example `http://localhost:4318`. Empty: nothing is sent.              |
| Payloads in the traces               | `OCPP_TELEMETRY_PAYLOADS`     | Core    | No       | `true` adds payloads, idTags and query arguments to the traces. Secrets show as `***`. Default: `false`.                    |

`OCPP_GATEWAY_ID` comes from the gateway program (ocpp-gateway#2).
[ADR 0028](adr/0028-gateway-node-id-setting.md) adds it to the closed list of
ADR 0022. [ADR 0034](adr/0034-api-token-over-tls.md) adds the API token, the API
certificate and the API key. [ADR 0038](adr/0038-payloads-in-traces.md) adds the
switch for payloads in the traces. [ADR 0040](adr/0040-operators.md) adds the
station domain and the certificates by host name.
[ADR 0047](adr/0047-security-profiles-of-ocpp-2.md) adds the switch for security
profile 0. [ADR 0051](adr/0051-second-station-address.md) adds the second address
of the gateway.

Values that the spec leaves to the CSMS are not settings. The heartbeat interval
and the retry interval of BootNotification come from the Decider's answer. The
engine's own timings are fixed values, each documented with its source: how long
it waits for a station's reply, the Decider deadline and the websocket ping.

The default listener addresses are `:8080` for the API (core) and `:9000` for
stations (gateway), so both fit on one host.

## Traces, metrics and logs

Both programs track everything they do with OpenTelemetry
([ADR 0037](adr/0037-opentelemetry.md)).

- Each message is one trace, from the station's socket through the queue, the
  core and its queries, to the Decider of the CSMS.
- A command of the CSMS continues the trace of the CSMS. The station's answer is
  a trace of its own, linked to the command.
- Each log line of a message carries its trace id.
- Telemetry never holds a password. It holds payloads, idTags and query
  arguments only when `OCPP_TELEMETRY_PAYLOADS` is `true`.

[telemetry.md](telemetry.md) is the guide for the operator.

## Technical stack

| Choice       | Rule                                                                                 | ADR                                                    |
| ------------ | ------------------------------------------------------------------------------------ | ------------------------------------------------------ |
| Language     | Go, as in the primitive libraries                                                    | [0010](adr/0010-pure-go-core-replaceable-transport.md) |
| Database     | PostgreSQL 16 or later; in-memory store for tests and embedding                      | [0045](adr/0045-postgresql-16-or-later.md)             |
| Architecture | Full DDD and CQRS in each version engine                                             | [0019](adr/0019-ddd-and-cqrs.md)                       |
| Data access  | sqlc, no ORM; migrations on start                                                    | [0020](adr/0020-sqlc-and-migrations.md)                |
| Dependencies | Standard library first                                                               | [0021](adr/0021-standard-library-first.md)             |
| AI           | AGENTS.md in every repository; MCP server on the API address; no AI reasoning inside the engine | [0024](adr/0024-ai-first.md)                           |

Allowed modules outside the standard library: github.com/coder/websocket in
ocppws; gRPC and protobuf; grpc-gateway; pgx behind database/sql;
golang-migrate; golang.org/x/text for the slug of an operator; OpenTelemetry
([ADR 0037](adr/0037-opentelemetry.md)); ocppqueue, which has the client of each
queue server; testcontainers-go in test files only, for PostgreSQL through
evcorehq/testkit ([ADR 0029](adr/0029-testcontainers-for-integration-tests.md)).
Logging is log/slog. Tests use `testing` only, plus `testdb` for integration
tests. sqlc and buf are build tools, not dependencies.

## Testing toward certification

The certification test cases set the order of the work, and the spec sets the
content of every test ([ADR 0023](adr/0023-test-first-toward-certification.md)).

- Octane is the test tool. Its stories derive from the spec and carry no test
  case ids.
- CitrineOS v2.1.0 is the behaviour baseline. Its results are recorded once per
  version in evcorehq/ocpp-conformance, so pull request CI does not start it.
- The certification map (test case ids only) and the discrepancy log live in
  evcorehq/ocpp-conformance.
- Operator steps go through Octane's control contract. The control adapters live
  in ocpp-conformance, outside every CSMS under test. The engine and tcsms
  carry no test-only code.
- Every engine test names the spec section it checks.
- Every repository follows the same testing policy, in its
  `docs/testing.md`: four test levels (unit, functional, integration on
  PostgreSQL 16 in Testcontainers, end-to-end with Octane) and coverage
  floors.

## Where to read more

- The decisions: [docs/adr](adr/README.md).
- The spec: [aasanchez/ocpp.md](https://github.com/aasanchez/ocpp.md)
  (OCPP16.md, OCPP201.md, OCPP21.md).
- The behaviour baseline: [CitrineOS](https://citrineos.github.io/).
