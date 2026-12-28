# session16

```go
import "github.com/evcorehq/ocpp/session16"
```

Package session16 runs the OCPP-J session of each Charge Point connection on the
Central System side: it reads the frames a Charge Point sends, answers its
CALLs, sends the CALLs of the Central System and matches their answers.

A [Runner] takes raw text frames and writes raw text frames through a [Sender].
It parses each frame with github.com/evcorehq/ocpp16j and keeps the session
rules of github.com/evcorehq/ocppcore: the CALLs in flight in each direction,
their timeouts, one CALL of the Central System on the wire at a time, and an
answer on the wire before any CALL of the Central System that follows it (OCPP-J
1.6 section 4.1.1). It hands every CALL of the Charge Point to a [HandleFunc],
which answers it, for example dispatch.Dispatcher.HandleCall.

The Runner keeps the session in an [ocppcore.SessionStore], not in memory, so
any instance of the program can take the CALLs of any Charge Point. The callers
of [Runner.Call] wait in memory. The answer to such a CALL must reach the Runner
that sent it: another Runner drops the answer, and Call returns [ErrNoAnswer].

The package knows no message name: it parses the OCPP-J frame, and the
HandleFunc and the caller of Call deal with the Payload.

## Example

A Charge Point sends a Heartbeat (OCPP 1.6 section 4.6) and the Runner sends the
answer of the HandleFunc.

```go
package main

import (
    "context"
    "encoding/json"
    "fmt"
    "time"

    "github.com/evcorehq/ocpp/session16"
    "github.com/evcorehq/ocpp16/chargepoint"
    "github.com/evcorehq/ocpp16j"
    "github.com/evcorehq/ocppcore"
)

// printSender prints each frame instead of writing it to a socket.
type printSender struct{}

func (printSender) Send(
    _ context.Context,
    _ session16.Connection,
    frame []byte,
) error {
    fmt.Println(string(frame))

    return nil
}

// A Charge Point sends a Heartbeat (OCPP 1.6 section 4.6) and the Runner
// sends the answer of the HandleFunc.
func main() {
    runner := session16.New(session16.Config{
        Store:  new(ocppcore.MemoryStore),
        Sender: printSender{},
        Handle: func(
            _ context.Context,
            _ chargepoint.Identity,
            call ocpp16j.Call,
            receivedAt time.Time,
        ) (ocpp16j.Message, error) {
            payload := fmt.Sprintf(`{"currentTime":%q}`,
                receivedAt.Format(time.RFC3339))

            return ocpp16j.NewCallResult(
                call.UniqueId(),
                json.RawMessage(payload),
            )
        },
        Answered: nil,
        Lock:     nil,
        Timeout:  ocppcore.ResponseTimeout,
        Now:      nil,
    })

    ctx := context.Background()
    conn := session16.Connection{Identity: "CP001", ConnectionId: "conn-1"}

    err := runner.Open(ctx, conn)
    if err != nil {
        fmt.Println(err)
    }

    receivedAt, err := time.Parse(time.RFC3339, "2013-02-01T20:53:32Z")
    if err != nil {
        fmt.Println(err)
    }

    err = runner.Frame(ctx, conn, []byte(`[2,"19223201","Heartbeat",{}]`),
        receivedAt)
    if err != nil {
        fmt.Println(err)
    }

}
```

Output:

```text
[3,"19223201",{"currentTime":"2013-02-01T20:53:32Z"}]
```

## Config

| Field | Type | What it holds |
| --- | --- | --- |
| `Store` | `ocppcore.SessionStore` | Store keeps the session of each connected Charge Point. |
| `Sender` | `Sender` | Sender writes frames to the Charge Points. |
| `Handle` | `HandleFunc` | Handle answers the CALLs of the Charge Points. |
| `Answered` | `AnsweredFunc` | Answered sees each answer to a CALL of the Central System. Nil means that nothing but the caller of [Runner.Call] needs the answers. |
| `Lock` | `LockFunc` | Lock holds a Charge Point across core instances while [Runner.Call] sends a CALL. Nil means no such lock, for one core instance. In either case the Runner orders the work of each Charge Point in its own process, so Open, Closed, Frame and Call never save over each other's session. |
| `Timeout` | `time.Duration` | Timeout is how long a CALL in either direction waits for its answer. Zero means [ocppcore.ResponseTimeout]. |
| `Now` | `func() time.Time` | Now returns the current time. Nil means time.Now. |

## Reference

| Name | What it is |
| --- | --- |
| [`AnsweredFunc`](https://pkg.go.dev/github.com/evcorehq/ocpp/session16#AnsweredFunc) | AnsweredFunc sees the CALLRESULT or CALLERROR that answers call, a CALL of the Central System. |
| [`Config`](https://pkg.go.dev/github.com/evcorehq/ocpp/session16#Config) | Config holds what a Runner needs. |
| [`Connection`](https://pkg.go.dev/github.com/evcorehq/ocpp/session16#Connection) | Connection names one WebSocket connection of a Charge Point. |
| [`HandleFunc`](https://pkg.go.dev/github.com/evcorehq/ocpp/session16#HandleFunc) | HandleFunc answers a CALL of a Charge Point received at receivedAt, with the CALLRESULT or CALLERROR to send. |
| [`LockFunc`](https://pkg.go.dev/github.com/evcorehq/ocpp/session16#LockFunc) | LockFunc keeps the frames of the Charge Point from being handled until unlock is called, so a CALL of the Central System never overtakes the answer to a CALL of the Charge Point that is still being handled (OCPP-J 1.6 section 4.1.1). |
| [`Runner`](https://pkg.go.dev/github.com/evcorehq/ocpp/session16#Runner) | Runner runs the OCPP-J sessions of Charge Point connections. |
| [`New`](https://pkg.go.dev/github.com/evcorehq/ocpp/session16#New) | New returns a Runner with the given Config. |
| [`Sender`](https://pkg.go.dev/github.com/evcorehq/ocpp/session16#Sender) | Sender writes a text frame to the Charge Point on a connection. |
| [`Subprotocol`](https://pkg.go.dev/github.com/evcorehq/ocpp/session16#Subprotocol) | Subprotocol is the WebSocket subprotocol of OCPP 1.6 over JSON (OCPP-J 1.6 section 3.1.2). |
| [`ErrOffline`](https://pkg.go.dev/github.com/evcorehq/ocpp/session16#ErrOffline) | ErrOffline reports that the Charge Point has no open connection, or that it closed before it answered. |
| [`ErrNoAnswer`](https://pkg.go.dev/github.com/evcorehq/ocpp/session16#ErrNoAnswer) | ErrNoAnswer reports that the Charge Point did not answer a CALL in time (OCPP-J 1.6 section 4.1.1). |
| [`ErrMalformed`](https://pkg.go.dev/github.com/evcorehq/ocpp/session16#ErrMalformed) | ErrMalformed reports a frame that is not a valid OCPP-J message. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp/session16).
This package is part of [`ocpp`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[ErrNoAnswer]: https://pkg.go.dev/github.com/evcorehq/ocpp/session16#ErrNoAnswer
[HandleFunc]: https://pkg.go.dev/github.com/evcorehq/ocpp/session16#HandleFunc
[Runner.Call]: https://pkg.go.dev/github.com/evcorehq/ocpp/session16#Runner.Call
[Runner]: https://pkg.go.dev/github.com/evcorehq/ocpp/session16#Runner
[Sender]: https://pkg.go.dev/github.com/evcorehq/ocpp/session16#Sender
[ocppcore.ResponseTimeout]: https://pkg.go.dev/github.com/evcorehq/ocppcore#ResponseTimeout
[ocppcore.SessionStore]: https://pkg.go.dev/github.com/evcorehq/ocppcore#SessionStore
