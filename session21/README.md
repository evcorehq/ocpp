# session21

```go
import "github.com/evcorehq/ocpp/session21"
```

Package session21 runs the OCPP-J session of each Charging Station connection on
the CSMS side: it reads the frames a Charging Station sends, answers its CALLs,
sends the CALLs of the CSMS and matches their answers.

A [Runner] takes raw text frames and writes raw text frames through a [Sender].
It parses each frame with github.com/evcorehq/ocpp21j and keeps the session
rules of github.com/evcorehq/ocppcore: the CALLs in flight in each direction,
their timeouts, one CALL of the CSMS on the wire at a time, and an answer on the
wire before any CALL of the CSMS that follows it (Part 4, section 4.1.1). It
hands every CALL of the Charging Station to a [HandleFunc], which answers it,
for example dispatch.Dispatcher.HandleCall.

OCPP 2.1 adds two message types. A CALLRESULT of the Charging Station that
breaks the spec gets a CALLRESULTERROR (Part 2, Generic Requirements, FR.06);
the Check of the [Config], for example dispatch.CheckResponse, finds the fault
in its Payload. A SEND goes to a [SendFunc], for example
dispatch.Dispatcher.HandleSend, and gets no answer (Part 4, section 4.2.4).

The Runner keeps the session in an [ocppcore.SessionStore], not in memory, so
any instance of the program can take the CALLs of any Charging Station. The
callers of [Runner.Call] wait in memory. The answer to such a CALL must reach
the Runner that sent it: another Runner drops the answer, and Call returns
[ErrNoAnswer].

The package knows no message name: it parses the OCPP-J frame, and the
HandleFunc and the caller of Call deal with the Payload.

## Example

A Charging Station sends a Heartbeat (use case G02) and the Runner sends the
answer of the HandleFunc.

```go
package main

import (
    "context"
    "encoding/json"
    "fmt"
    "time"

    "github.com/evcorehq/ocpp/session21"
    "github.com/evcorehq/ocpp21j"
    "github.com/evcorehq/ocppcore"
)

// printSender prints each frame instead of writing it to a socket.
type printSender struct{}

func (printSender) Send(
    _ context.Context,
    _ session21.Connection,
    frame []byte,
) error {
    fmt.Println(string(frame))

    return nil
}

// A Charging Station sends a Heartbeat (use case G02) and the Runner
// sends the answer of the HandleFunc.
func main() {
    runner := session21.New(session21.Config{
        Store:  new(ocppcore.MemoryStore),
        Sender: printSender{},
        Handle: func(
            _ context.Context,
            _ ocpp21j.ChargingStationIdentity,
            call ocpp21j.Call,
            receivedAt time.Time,
        ) (ocpp21j.Message, error) {
            payload := fmt.Sprintf(`{"currentTime":%q}`,
                receivedAt.Format(time.RFC3339))

            return ocpp21j.NewCallResult(
                call.MessageId(),
                json.RawMessage(payload),
            )
        },
        HandleSend: nil,
        Sending:    nil,
        Check:      nil,
        Answered:   nil,
        Lock:       nil,
        Timeout:    ocppcore.ResponseTimeout,
        Now:        nil,
    })

    ctx := context.Background()

    identity, err := ocpp21j.NewChargingStationIdentity("CS001")
    if err != nil {
        fmt.Println(err)
    }

    conn := session21.Connection{Identity: identity, ConnectionId: "conn-1"}

    err = runner.Open(ctx, conn)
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
| `Store` | `ocppcore.SessionStore` | Store keeps the session of each connected Charging Station. |
| `Sender` | `Sender` | Sender writes frames to the Charging Stations. |
| `Handle` | `HandleFunc` | Handle answers the CALLs of the Charging Stations. |
| `HandleSend` | `SendFunc` | HandleSend takes the SEND messages of the Charging Stations. Nil means that the Runner drops them. |
| `Sending` | `SendingFunc` | Sending sees each CALL of the CSMS before it is sent. Nil means that nothing needs to. |
| `Check` | `func(action ocpp21j.Action, payload json.RawMessage) error` | Check checks the Payload of each CALLRESULT that answers a CALL of the CSMS. A CALLRESULT with a fault gets a CALLRESULTERROR (Part 2, Generic Requirements, FR.06), and still goes to the caller of [Runner.Call]. When the error is or wraps an [\*ocpp21j.PayloadError], the CALLRESULTERROR has its ErrorCode. dispatch.CheckResponse is one. Nil means that no Payload is checked. |
| `Answered` | `AnsweredFunc` | Answered sees each answer to a CALL of the CSMS. Nil means that nothing but the caller of [Runner.Call] needs the answers. |
| `Lock` | `LockFunc` | Lock holds a Charging Station across core instances while [Runner.Call] sends a CALL. Nil means no such lock, for one core instance. In either case the Runner orders the work of each Charging Station in its own process, so Open, Closed, Frame and Call never save over each other's session. |
| `Timeout` | `time.Duration` | Timeout is how long a CALL in either direction waits for its answer. Zero means [ocppcore.ResponseTimeout]. |
| `Now` | `func() time.Time` | Now returns the current time. Nil means time.Now. |

## Reference

| Name | What it is |
| --- | --- |
| [`AnsweredFunc`](https://pkg.go.dev/github.com/evcorehq/ocpp/session21#AnsweredFunc) | AnsweredFunc sees the CALLRESULT or CALLERROR that answers call, a CALL of the CSMS. |
| [`Config`](https://pkg.go.dev/github.com/evcorehq/ocpp/session21#Config) | Config holds what a Runner needs. |
| [`Connection`](https://pkg.go.dev/github.com/evcorehq/ocpp/session21#Connection) | Connection names one WebSocket connection of a Charging Station. |
| [`HandleFunc`](https://pkg.go.dev/github.com/evcorehq/ocpp/session21#HandleFunc) | HandleFunc answers a CALL of a Charging Station received at receivedAt, with the CALLRESULT or CALLERROR to send. |
| [`LockFunc`](https://pkg.go.dev/github.com/evcorehq/ocpp/session21#LockFunc) | LockFunc keeps the frames of the Charging Station from being handled until unlock is called, so a CALL of the CSMS never overtakes the answer to a CALL of the Charging Station that is still being handled (Part 4, section 4.1.1). |
| [`Runner`](https://pkg.go.dev/github.com/evcorehq/ocpp/session21#Runner) | Runner runs the OCPP-J sessions of Charging Station connections. |
| [`New`](https://pkg.go.dev/github.com/evcorehq/ocpp/session21#New) | New returns a Runner with the given Config. |
| [`SendFunc`](https://pkg.go.dev/github.com/evcorehq/ocpp/session21#SendFunc) | SendFunc takes a SEND message of a Charging Station received at receivedAt. |
| [`Sender`](https://pkg.go.dev/github.com/evcorehq/ocpp/session21#Sender) | Sender writes a text frame to the Charging Station on a connection. |
| [`SendingFunc`](https://pkg.go.dev/github.com/evcorehq/ocpp/session21#SendingFunc) | SendingFunc sees each CALL of the CSMS before the Runner puts it in the outbox, while it holds the Charging Station: no frame of the station is handled meanwhile. |
| [`Subprotocol`](https://pkg.go.dev/github.com/evcorehq/ocpp/session21#Subprotocol) | Subprotocol is the WebSocket subprotocol of OCPP 2.1 over JSON (Part 4, section 3.1.2). |
| [`ErrOffline`](https://pkg.go.dev/github.com/evcorehq/ocpp/session21#ErrOffline) | ErrOffline reports that the Charging Station has no open connection, or that it closed before it answered. |
| [`ErrNoAnswer`](https://pkg.go.dev/github.com/evcorehq/ocpp/session21#ErrNoAnswer) | ErrNoAnswer reports that the Charging Station did not answer a CALL in time (Part 4, section 4.1.1). |
| [`ErrMalformed`](https://pkg.go.dev/github.com/evcorehq/ocpp/session21#ErrMalformed) | ErrMalformed reports a frame that is not a valid OCPP-J message. |
| [`ErrResultRefused`](https://pkg.go.dev/github.com/evcorehq/ocpp/session21#ErrResultRefused) | ErrResultRefused reports a CALLRESULTERROR: the Charging Station could not process a CALLRESULT of the CSMS (Part 4, section 4.2.3). |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp/session21).
This package is part of [`ocpp`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Config]: https://pkg.go.dev/github.com/evcorehq/ocpp/session21#Config
[ErrNoAnswer]: https://pkg.go.dev/github.com/evcorehq/ocpp/session21#ErrNoAnswer
[HandleFunc]: https://pkg.go.dev/github.com/evcorehq/ocpp/session21#HandleFunc
[Runner.Call]: https://pkg.go.dev/github.com/evcorehq/ocpp/session21#Runner.Call
[Runner]: https://pkg.go.dev/github.com/evcorehq/ocpp/session21#Runner
[SendFunc]: https://pkg.go.dev/github.com/evcorehq/ocpp/session21#SendFunc
[Sender]: https://pkg.go.dev/github.com/evcorehq/ocpp/session21#Sender
[\*ocpp21j.PayloadError]: https://pkg.go.dev/github.com/evcorehq/ocpp21j#PayloadError
[ocppcore.ResponseTimeout]: https://pkg.go.dev/github.com/evcorehq/ocppcore#ResponseTimeout
[ocppcore.SessionStore]: https://pkg.go.dev/github.com/evcorehq/ocppcore#SessionStore
