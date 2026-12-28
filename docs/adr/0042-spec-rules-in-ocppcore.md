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

The package `engine` of ocppcore has the rules of the three versions behind one
API: it reads a frame, and gives the next state of the session and the frames to
send. The package `session` of this repository runs that engine for each
connection. It imports no database, so another program can use it with its own
`ocppcore.SessionStore`. The gRPC adapters are here too, as `grpc16`, `grpc201`
and `grpc21`. The station registry has the credentials of the spec, so it is in
ocppcore.

This record changes ADR 0007: ocppcore knows the messages, through the version
engines that it imports.

## Consequences

- The version engines import neither ocppcore nor this repository, so
  ocppcore can import them.
- A team can take ocppcore, store its state in its own tables, and connect it to
  its own transport.
- A version engine alone no longer runs a connection. A program that wants that
  uses the package `session` of this repository.
- The session has a revision in the store. Two core instances that work on the
  same station at once cannot overwrite the session of each other. A sequence
  gives the revisions, so none comes back after a session is deleted.
