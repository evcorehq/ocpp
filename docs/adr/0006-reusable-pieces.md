# ADR 0006: Reusable pieces, one repository each

- **Status:** Accepted
- **Date:** 2026-12-20

## Context

The maintainer's rule, 2026-12-20: "My goal is to every piece could be used not
just for us, by anyone any other project". An engine built as one module would
force a project that needs only the websocket transport, or only the 1.6
session, to take everything.

## Decision

Every piece can be used alone, by anyone, in any other project. The engine is
split into pieces, each a Go module in its own repository:

| Piece                 | Repository                                         |
| --------------------- | -------------------------------------------------- |
| OCPP-J session        | evcorehq/ocppcore                                  |
| OCPP-J over WebSocket | evcorehq/ocppj-ws                                  |
| OCPP security         | evcorehq/ocppsecurity (from M2)                    |
| API contracts         | evcorehq/ocppapi                                   |
| OCPP-J gateway        | evcorehq/ocpp-gateway                              |
| Version engines       | evcorehq/ocpp16, evcorehq/ocpp201, evcorehq/ocpp21 |
| The core              | evcorehq/ocpp                                      |
| Reference CSMS        | evcorehq/reference-csms                            |
| Conformance kit       | evcorehq/ocpp-conformance                          |

For each piece:

- One job, named in the spec's words.
- A public API with godoc and runnable examples.
- No import of the engine. A piece depends only on the standard library, the
  primitive libraries and the pieces below it.
- It runs alone: in-memory defaults, and tests that need no other piece.
- No logic hides in `internal/`. Each program only composes pieces and reads its
  settings.

## Consequences

- Imports run one way, from the low pieces up to the two programs. No piece
  imports the gateway or evcorehq/ocpp.
- A part that shares the dependencies and the release rhythm of its repository
  stays there as a public package. Examples: the station registry in
  evcorehq/ocpp, the device model in evcorehq/ocpp201.
- Each repository needs CI, a release script and signed tags. A repository is
  created only when its milestone starts, and all share one tooling template.
- A change flows upward in order: the piece, the repositories that import it,
  then the pin here. Until a piece reaches v1.0.0, repositories pin each other
  by commit.
