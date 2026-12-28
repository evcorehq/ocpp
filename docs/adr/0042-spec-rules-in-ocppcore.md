# 0042. The spec goes in ocppcore, everything else here

- Status: Accepted
- Date: 2026-12-28

## Context

A team that has its own database cannot use the engine today without this
repository. The code that joins the three OCPP versions is in `cmd/ocpp`, a
`main` package, so nobody can import it.

[ADR 0007](0007-ocppcore-session-mechanics.md) gives ocppcore only the rules that
the versions share, and the version engines import it. So ocppcore cannot import
the version engines without a cycle between repositories.

The packages `session` of the version engines mix two things. They apply the
rules of OCPP-J section 4.1, and they run a connection: its open and its close,
its locks and the callers that wait for an answer. The spec does not define the
second part.

## Decision

One rule says where code goes:

- If the OCPP spec defines it, it goes in ocppcore or in a module below it.
- If the spec does not define it, it goes in this repository.

| Code | Where | Why |
| --- | --- | --- |
| One CALL in flight, the answer that ends a CALL, the timeout of a CALL | ocppcore | OCPP-J section 4.1 |
| The answer to each message, the state of a station, its password and security profile | ocppcore, and the version engines below it | OCPP 1.6 with its Security Whitepaper, OCPP 2.0.1 and 2.1 Part 2 |
| Running a connection, "the newest connection wins" ([ADR 0013](0013-duplicate-connection-newest-wins.md)) | This repository | The spec does not define it |
| The gateway link, the queue, the APIs, operators, administration, telemetry | This repository | The spec does not define them |
| SQL, migrations, settings | This repository | Only this repository opens a database |

The code moves in steps. The first step brings the packages that run a
connection here, as `session16`, `session201` and `session21`. They import no
database, so another program can use them with its own `ocppcore.SessionStore`. The
next step brings the gRPC adapters of the version engines, as `grpc16`,
`grpc201` and `grpc21`.

This record changes ADR 0007: ocppcore will know the messages, through the version
engines that it imports.

## Consequences

- The version engines will import neither ocppcore nor this repository, so
  ocppcore can import them.
- A team can take ocppcore, store its state in its own tables, and connect it to
  its own transport.
- A version engine alone no longer runs a connection. A program that wants that
  uses the session package of its version from this repository.
- Until the version engines drop their copy, the code of the sessions and of the
  gRPC adapters exists twice. A fix goes in this repository.
