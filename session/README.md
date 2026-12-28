# session

[![Go Reference](https://pkg.go.dev/badge/github.com/evcorehq/ocpp/session.svg)](https://pkg.go.dev/github.com/evcorehq/ocpp/session)

Package `session` runs the conversation with each station. The rules of OCPP are
in the [`engine`](https://github.com/evcorehq/ocppcore/tree/main/engine) of
ocppcore. This package adds what a running program needs around them: it loads
and saves the session, keeps the messages of a station in order, and gives each
answer to the caller that waits for it.

It imports no database, no queue and no network. Those are ports:

| Port | Job | In the core |
| --- | --- | --- |
| `ocppcore.SessionStore` | Keeps the session of each station | [`postgres.Sessions`](../postgres) |
| `Sender` | Writes a frame to a station | [`link.Server`](../link) |
| `Exchange` | Joins several instances. Leave it out for one instance | [`link.Server`](../link) |

## Use it

```go
runner := session.New(session.Config{
    Engine: func() *engine.Engine { return rules },
    Store:  store,
    Sender: sender,
})
```

| When | Call |
| --- | --- |
| A station connected | `Open` |
| A station sent a frame | `Frame` |
| The connection closed | `Closed` |
| The CSMS sends a command | `Call`, which waits for the answer |
| Another instance posted work | `Work` |

[`example_functional_test.go`](example_functional_test.go) and
[`examples/csms16`](../examples/csms16) are whole programs on it.

## A command over several instances

```text
Call (instance A) --Post--> Work (any instance) --> station
     ^                                                 |
     +------------- Reply <-- Frame (any instance) <---+
```

The address of the caller stays in the session with the CALL. So the instance
that gets the answer of the station can be another one than the one that sent
the CALL.

## Files

| File | What it holds |
| --- | --- |
| `runner.go` | `Runner`: Open, Frame and Closed |
| `call.go` | `Call`: a command and its answer |
| `exchange.go` | The work between instances |
| `locks.go` | The order of a station in one instance, without an `Exchange` |
| `ports.go` | The ports and the types that they use |

[Back to ocpp](../README.md)
