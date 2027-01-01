# session

```go
import "github.com/evcorehq/ocpp/session"
```

Package session runs the OCPP-J sessions of the stations on the CSMS side, for
every OCPP version: it takes the frames that a station sends, sends the CALLs of
the CSMS and hands each answer to the caller that waits for it.

The rules of the spec are in package engine of github.com/evcorehq/ocppcore. A
[Runner] adds what a running program needs around them ([ADR
0042](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0042-spec-rules-in-ocppcore.md)):
it loads and saves the session, orders the work of each station, writes the
frames through a [Sender], and gives each answer to the caller of [Runner.Call].

The Runner keeps the session in an [ocppcore.SessionStore], not in memory, so
any instance of the program can serve any station. Several instances need an
[Exchange]: it brings a CALL to the instance that works on the station, and the
answer back to the instance that has the caller. Without one, the Runner serves
a program with one instance.

The package imports no database.

## Example

The CSMS clears the cache of a Charge Point (OCPP 1.6 section 5.4) and waits for
the answer.

```go
package main

import (
    "context"
    "fmt"
    "time"

    "github.com/evcorehq/ocpp/session"
    "github.com/evcorehq/ocpp16/memstore"
    "github.com/evcorehq/ocppcore"
    "github.com/evcorehq/ocppcore/engine"
    "github.com/evcorehq/ocppcore/registry"
)

// chargePoint stands in for the socket of a Charge Point. It accepts every
// CALL that it gets.
type chargePoint struct {
    frames chan []byte
}

func (c chargePoint) Send(
    _ context.Context, _ session.Connection, frame []byte,
) error {
    fmt.Println("to the station:", string(frame))

    c.frames <- []byte(`[3,"19223201",{"status":"Accepted"}]`)

    return nil
}

// The CSMS clears the cache of a Charge Point (OCPP 1.6 section 5.4) and waits
// for the answer.
func main() {
    rules := engine.New(engine.Config{
        Stations: new(registry.Memory), Store16: memstore.New(),
    })
    station := chargePoint{frames: make(chan []byte)}
    runner := session.New(session.Config{
        Engine: func() *engine.Engine { return rules },
        Store:  new(ocppcore.MemoryStore),
        Sender: station,
    })

    ctx, stop := context.WithCancel(context.Background())
    defer stop()

    conn := session.Connection{
        StationID: "CP001", ConnectionID: "conn-1", Subprotocol: engine.OCPP16,
    }

    err := runner.Open(ctx, conn)
    if err != nil {
        fmt.Println(err)

        return
    }

    // The program that holds the socket gives each frame to the Runner.
    go func() {
        for {
            select {
            case frame := <-station.frames:
                _ = runner.Frame(ctx, conn, frame, time.Now())
            case <-ctx.Done():
                return
            }
        }
    }()

    // Give each CALL a new message ID, for example with ocpp16j.NewUniqueId.
    call, err := rules.Read(
        engine.OCPP16, []byte(`[2,"19223201","ClearCache",{}]`),
    )
    if err != nil {
        fmt.Println(err)

        return
    }

    answer, err := runner.Call(ctx, session.Command{
        StationID: "CP001", Subprotocol: engine.OCPP16, Call: call,
    })
    if err != nil {
        fmt.Println(err)

        return
    }

    fmt.Println("answer:", string(answer.Payload))
}
```

Output:

```text
to the station: [2,"19223201","ClearCache",{}]
answer: {"status":"Accepted"}
```

## Config

| Field | Type | What it holds |
| --- | --- | --- |
| `Engine` | `func() *engine.Engine` | Engine returns the rules of the OCPP versions. The Runner asks for it once for each message, so the program can replace the Deciders in it. |
| `Store` | `ocppcore.SessionStore` | Store keeps the session of each connected station. |
| `Sender` | `Sender` | Sender writes frames to the stations. |
| `Receive` | `ReceiveFunc` | Receive surrounds the handling of each message of a station. Nil means that nothing does. |
| `Exchange` | `Exchange` | Exchange joins the instances of the program. Nil means that there is one instance. |
| `Timeout` | `time.Duration` | Timeout is how long a CALL in either direction waits for its answer. Zero means [ocppcore.ResponseTimeout]. |
| `Now` | `func() time.Time` | Now returns the current time. Nil means time.Now. |

## Reference

| Name | What it is |
| --- | --- |
| [`FromContext`](https://pkg.go.dev/github.com/evcorehq/ocpp/session#FromContext) | FromContext returns the session of NewContext, and whether ctx has one. |
| [`NewContext`](https://pkg.go.dev/github.com/evcorehq/ocpp/session#NewContext) | NewContext returns a context for the saves that belong to current: those of a message of its station, or of a CALL of the CSMS for it. |
| [`Command`](https://pkg.go.dev/github.com/evcorehq/ocpp/session#Command) | Command is a CALL of the CSMS for a station. |
| [`Config`](https://pkg.go.dev/github.com/evcorehq/ocpp/session#Config) | Config holds what a Runner needs. |
| [`Connection`](https://pkg.go.dev/github.com/evcorehq/ocpp/session#Connection) | Connection names one WebSocket connection of a station. |
| [`Exchange`](https://pkg.go.dev/github.com/evcorehq/ocpp/session#Exchange) | Exchange joins the instances of a program that serve the same stations. |
| [`ReceiveFunc`](https://pkg.go.dev/github.com/evcorehq/ocpp/session#ReceiveFunc) | ReceiveFunc surrounds the handling of a message that the station sent on conn, for example to measure it. |
| [`Runner`](https://pkg.go.dev/github.com/evcorehq/ocpp/session#Runner) | Runner runs the OCPP-J sessions of station connections. |
| [`New`](https://pkg.go.dev/github.com/evcorehq/ocpp/session#New) | New returns a Runner with the given Config. |
| [`Sender`](https://pkg.go.dev/github.com/evcorehq/ocpp/session#Sender) | Sender writes a text frame to the station on a connection. |
| [`ErrOffline`](https://pkg.go.dev/github.com/evcorehq/ocpp/session#ErrOffline) | ErrOffline reports that the station has no open connection with the OCPP version. |
| [`ErrNoAnswer`](https://pkg.go.dev/github.com/evcorehq/ocpp/session#ErrNoAnswer) | ErrNoAnswer reports that the station did not answer a CALL in time (OCPP-J section 4.1.1), or that the connection closed before it answered. |
| [`ErrNotSent`](https://pkg.go.dev/github.com/evcorehq/ocpp/session#ErrNotSent) | ErrNotSent reports a CALL that had no turn on the wire within the timeout, because an earlier CALL waited for its answer (OCPP-J section 4.1.1). |
| [`ErrInvalidAnswer`](https://pkg.go.dev/github.com/evcorehq/ocpp/session#ErrInvalidAnswer) | ErrInvalidAnswer reports an answer to a CALL that is no valid OCPP-J message. |
| [`ErrHandled`](https://pkg.go.dev/github.com/evcorehq/ocpp/session#ErrHandled) | ErrHandled reports a fault of a frame that is fully handled: the station got its answer, and the same frame again changes nothing. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp/session).
This package is part of [`ocpp`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Exchange]: https://pkg.go.dev/github.com/evcorehq/ocpp/session#Exchange
[Runner.Call]: https://pkg.go.dev/github.com/evcorehq/ocpp/session#Runner.Call
[Runner]: https://pkg.go.dev/github.com/evcorehq/ocpp/session#Runner
[Sender]: https://pkg.go.dev/github.com/evcorehq/ocpp/session#Sender
[ocppcore.ResponseTimeout]: https://pkg.go.dev/github.com/evcorehq/ocppcore#ResponseTimeout
[ocppcore.SessionStore]: https://pkg.go.dev/github.com/evcorehq/ocppcore#SessionStore
