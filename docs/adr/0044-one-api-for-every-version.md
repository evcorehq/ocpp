# 0044. One API for every OCPP version

- Status: Accepted
- Date: 2026-12-29
- Supersedes: [ADR 0015](0015-command-api-per-version.md)

## Context

ADR 0015 gave each OCPP version its own Command, Events and Data API. A CSMS with
stations of three versions then called three APIs. Of the 116 commands, 59 had
their own name. `CancelReservation` existed three times, with the same fields.

The caller also had to know the version of each station. The engine knows it
already: the station and the gateway agree on a subprotocol when the WebSocket
connection opens.

OCPP 2.1 mostly adds to 2.0.1. OCPP 1.6 differs more: other names, other shapes
and fewer fields.

## Decision

There is one Command API, one Events API and one Data API, in
[ocppapi](https://github.com/evcorehq/ocppapi). The Decider API stays one per
version.

### 1. Commands

- A request has the form and the names of OCPP 2.1. The commands that only OCPP
  1.6 has, such as `ChangeConfiguration`, keep their own form.
- The open connection of the station gives its version. The caller never sends it.
- Package `translate` of ocppapi makes the message of that version. Each rule
  there names the section of the spec it comes from.
- The spec always wins. When a version can't express the command, a field or a
  value, the engine refuses the request. It sends no message that means something
  else.
- The message libraries of the version check the translated CALL before it goes
  out.
- The answer has the CALL and the CALLRESULT as they went over the wire. So the
  caller can see what the translation did.

| Case | gRPC code |
| --- | --- |
| The version of the station does not have the command | `FAILED_PRECONDITION` |
| The version does not have the field or the value, or the request breaks the spec | `INVALID_ARGUMENT` |
| The station is not accepted yet | `FAILED_PRECONDITION` |
| The station is not connected | `UNAVAILABLE` |
| The station answers with a CALLERROR | `ABORTED`, with a `CallError` in the details |
| The command went out, and no answer came in time or before the connection closed | `DEADLINE_EXCEEDED` |

### 2. Events and data

- One event stream has the events of every station, in one order. Each event says
  in which version the station sent it, and has the form of that version. The
  engine does not translate what a station reports.
- The state and the transactions have the form of the version too. The last
  connection of the station, open or closed, gives the version. Data from before
  an upgrade of the station stays readable.
- `ListVariables` reads the device model of OCPP 2.0.1 and 2.1. OCPP 1.6 has no
  device model.

### 3. JSON

REST and MCP read and write the values of the spec: `"OnIdle"`, not
`"RESET_ENUM_TYPE_ON_IDLE"`. Package `specjson` of ocppapi does it. It is strict:
it refuses a field and a value that the message does not have.

### 4. Stored events

The stored events do not change. The table has the subprotocol of each event, so
the core wraps an event when it reads it. Migration 0013 adds an index for the
one stream.

## Consequences

- A CSMS sends one `Reset` to any station.
- 74 REST endpoints replace 144.
- The API still teaches the spec: the names and values are the ones of the spec,
  and the answer shows the real messages.
- This breaks every client of the old APIs. No old path stays.
- A caller that wants the exact message of OCPP 1.6 reads it from the answer. It
  can't write the message itself.
- When a new OCPP version comes, the request gets its new fields, and `translate`
  gets the rules for the older versions.
