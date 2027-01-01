# AGENTS.md

This file is for people and coding agents who change `ocpp`. It lists
the tools you need, the commands to run and the rules of the project.
[CONTRIBUTING.md](CONTRIBUTING.md) explains the pull request process.

## What this repository is

`ocpp` composes the evcore OCPP engine: the core program, its settings,
the station registry and the database migrations.

What belongs here:

- The core program under `cmd/ocpp`, and its settings. The settings list is
  closed: [docs/design.md](docs/design.md#settings) holds it, with the
  environment variable names. A new setting needs an ADR.
- The SQL migrations, embedded and run on start with golang-migrate
  (ADR 0031). Add each new file to the list in
  `migrations/migrations_functional_test.go`.
- The package `session`, which runs the connection of a station with the rules
  of ocppcore. It imports no database. A rule of the spec goes in ocppcore
  (ADR 0042).
- The servers of the Command, Events and Data APIs, under `grpcapi`. They serve
  every OCPP version (ADR 0044). The translation of a command is in the package
  `translate` of ocppapi, not here.
- The gRPC adapters of each OCPP version, under `grpc16`, `grpc201` and
  `grpc21`: the proto form of its events and of its read models, and the client
  of the Decider. They import no database.
- The gateway contract server and the Administration API server.
- The files of a release: `.goreleaser.yaml`, and the Linux packages under
  `packaging/` (ADR 0035, ADR 0046). A new setting also goes in `packaging/ocpp.env`
  when an operator needs it.
- The engine's design ([docs/design.md](docs/design.md)) and its
  architecture decision records ([docs/adr/](docs/adr/README.md)).

One rule decides (ADR 0042): what the OCPP spec defines goes in ocppcore or a
module below it. What the spec does not define goes here.

What belongs to another piece:

- The rules of OCPP-J for a CALL (pending CALLs, timeouts):
  [ocppcore](https://github.com/evcorehq/ocppcore).
- Message handling, domain, store and Decider ports of each version:
  [ocpp16](https://github.com/evcorehq/ocpp16),
  [ocpp201](https://github.com/evcorehq/ocpp201),
  [ocpp21](https://github.com/evcorehq/ocpp21). Only the gRPC
  adapters and the examples name an OCPP message here.
- The websocket: [ocppws](https://github.com/evcorehq/ocppws) and
  [ocppgateway](https://github.com/evcorehq/ocppgateway). In a small install,
  program `ocpp` runs package `server` of the gateway (ADR 0049). No other
  package here imports it.
- Protos and generated API code:
  [ocppapi](https://github.com/evcorehq/ocppapi).
- Business answers and idTags: the CSMS, for example
  [tcsms](https://github.com/evcorehq/tcsms).
- Test-only code: none in the engine. Control adapters live in
  [ocpp-conformance](https://github.com/evcorehq/ocpp-conformance).

The core holds no state in memory. Keep every session fact in PostgreSQL.

## Terminology

The code uses the words of the OCPP spec. Reading the code should feel like
reading the spec.

| Spec term | Meaning |
| --- | --- |
| CSMS | Charging Station Management System. The engine is its protocol layer, not a CSMS. |
| Charge Point (1.6), Charging Station (2.x) | The station that connects to the engine. The core calls it a station when the version does not matter. |
| Charge Point identity, Charging Station identity | The last segment of the websocket URL path (OCPP-J 1.6 and 2.x section 3.1.1). The key of the station registry and of the queue. |
| Subprotocol | `ocpp1.6`, `ocpp2.0.1` or `ocpp2.1`, negotiated on the websocket upgrade. It picks the version engine. |
| Security profile | 1, 2 or 3: how a station authenticates (OCPP 1.6 Security Whitepaper, 2.x Part 2 A). |
| Decider | The service the CSMS implements to give business answers. |
| Gateway contract | Connect, ConnectResult, Frame, Send, Closed, Close: the messages between gateway and core. |

## Prerequisites

- Go 1.26 or later (the minimum in `go.mod`).
- `make` and `git`.
- For `make lint`: [golangci-lint](https://golangci-lint.run/) v2.15.0, the
  version CI pins. It runs staticcheck, so staticcheck needs no install of
  its own.
- For `make lint-md`: [Node.js](https://nodejs.org/), for `npx`. The target
  runs markdownlint-cli at the version that CI pins.
- For `make format`: [gci](https://github.com/daixiang0/gci),
  [gofumpt](https://github.com/mvdan/gofumpt),
  [golines](https://github.com/segmentio/golines) and
  [ripgrep](https://github.com/BurntSushi/ripgrep) (`rg`).
- For `make test-integration`, `make test-coverage` and `make check`:
  Docker. The integration tests start PostgreSQL 16 in a container with
  Testcontainers ([docs/testing.md](docs/testing.md) section 5). Without
  Docker, a plain `go test ./...` skips them.

To build and test the Linux packages, you need
[GoReleaser](https://goreleaser.com/) v2.20.7, the version CI pins, and Docker:

```sh
goreleaser release --snapshot --clean --skip=sign
packaging/test/test-package.sh dist/evcore-ocpp_*_linux_amd64.deb dist/evcore-ocpp-server_*.deb
```

`make api-diff` and `make release-check` download their tools with `go run`.

## Commands

The `Makefile` is the same in every Go repository of the engine.

| Command | What it does |
| --- | --- |
| `make build` | Compile every package, and every command under `./cmd` into `bin/` |
| `make test` | Coverage run of every level, then the fuzzers |
| `make check` | Lint, unit, functional and integration tests, and build: what CI checks |
| `make test-unit` | Unit tests only (`*_test.go`, `-tags=unit`) |
| `make test-functional` | Functional tests only (`*_functional_test.go`, `-tags=functional`) |
| `make test-integration` | Integration tests only (`*_integration_test.go`, `-tags=integration`), on PostgreSQL 16 in Docker |
| `make test-race` | Every level with the race detector |
| `make test-coverage` | Every level under `-race`, each package held to its floor (70%, `cmd/*` 50%) |
| `make test-coverage-html` | The coverage report, in `reports/coverage.html` |
| `make test-example` | The `Example` functions |
| `make test-fuzz` | Each fuzz target for `FUZZ_TIME` (default `100000x`, inputs), if any |
| `make test-bench` | Benchmarks, saved to `reports/bench.txt`, if any |
| `make test-scripts` | The bats tests of the shell scripts (`scripts/*.bats`). Needs bats 1.13.0 |
| `make lint` | golangci-lint, go vet (also with `GOARCH=386`) and the test-levels check. It fails on any finding |
| `make lint-levels` | The test-levels check alone (docs/testing.md section 4) |
| `make lint-md` | markdownlint on every Markdown file. It fails on any finding |
| `make readmes` | Write the README of each package inside the module from its Go comments and examples |
| `make lint-readmes` | Check that those READMEs are up to date |
| `make format` | Format the code |
| `make api-diff` | Exported API changes compared with `origin/main` |
| `make release-check` | Exported API changes since the latest release, and the suggested next version |

## Rules

- **Stable rules are locked.** The check "Engine / Strictness" runs the rules of
  the OCPP spec in `strict/` of `ocpp-conformance` against the engine with this
  change. When a rule fails, correct the code. Never edit, skip or delete a
  stable rule, never change `strict/stable.lock`, and never run
  `scripts/strict.sh sign` or `remove`. If the rule looks wrong, stop and show
  the maintainer the text of the spec
  ([strict.md](https://github.com/evcorehq/ocpp-conformance/blob/main/docs/strict.md)).
- **Spec first.** Every OCPP rule cites its section, table, requirement id
  or errata item. When the code and the spec differ, the spec wins. The spec
  source is the repository `aasanchez/ocpp.md` (`OCPP16.md`, `OCPP201.md`,
  `OCPP21.md`).
- **Tie-breaker.** When the spec is not conclusive, follow EVerest
  (libocpp) and cite it.
- **Standard library first.** An outside module comes in only when the plan
  lists it. Add it to `depguard` in `golangci.yml` and to the "Dependencies"
  table of the README, with its reason. Logging is `log/slog`. Tests use
  `testing` only, plus `testdb` for integration tests: no testify.
- **One way imports.** Pieces import from the low pieces up to the two
  programs. No piece imports `ocppgateway` or `evcorehq/ocpp`.
- **Domain code is pure.** Domain packages import only the OCPP primitive
  libraries. They know no SQL, no gRPC, no queue and no websocket. Stores,
  queues and APIs are ports, with adapters in their own sub-packages.
- **Report, do not decide.** A library returns errors. It never panics, logs
  or exits. Only a `main` package under `./cmd` logs and exits.
- **Minimal API.** Export only what a caller needs. Weigh every new exported
  name.
- **Tests follow [docs/testing.md](docs/testing.md).** Each test file has
  one level (unit, functional, integration), set by its name and build
  constraint; a change adds the tests its section 3 asks for.
- **Definition of done.** A change updates the tests, examples, godoc,
  `doc.go`, README and a line under `Unreleased` in `CHANGELOG.md`, in the
  same pull request.
- **Package READMEs.** `make readmes` writes the README of every package
  below the module root. Change the package comment or the example, not the
  README.
- **Examples.** Each exported type that a caller starts from has an `Example`,
  which runs when it needs no server.
- **Open points.** When the plan leaves a point open that changes an API,
  stored data or a certification result, write your reading as "Proposal"
  in the ADR or pull request. Do not settle it alone.
- **Generated code.** Files from sqlc or buf are generated: change the
  `.sql` or `.proto` source and generate them again. Do not edit them by
  hand. golangci-lint skips them.
- **Branches** follow [Conventional Branch](https://conventionalbranch.org/):
  `feature/`, `bugfix/`, `hotfix/`, `release/` or `chore/`, then a short
  description in lower case with hyphens.
- **Commits** follow [Conventional Commits](https://www.conventionalcommits.org/).
  Mark a breaking change with `type!:` or a `BREAKING CHANGE:` footer.
- **No AI attribution** in commits, pull requests, issues, reviews or code
  comments.
- **Plain language** (ISO 24495-1) in docs, godoc and error text: lead with
  the point, short sentences, active voice.
