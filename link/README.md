# link

```go
import "github.com/evcorehq/ocpp/link"
```

Package link is the core side of the gateway contract: it serves the charging
station connections that a gateway node holds.

The gateway and the core are two programs ([ADR
0009](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0009-gateway-apart-from-core.md)).
The gateway holds the station sockets and moves raw text. It puts a Connect,
Frame or Closed message on the queue port for each event of a socket, and the
core answers with ConnectResult, Send and Close ([ADR
0011](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0011-gateway-contract-over-queue.md)).
The messages are those of package github.com/evcorehq/ocppapi/gateway.

A [Hub] takes the messages for the core from the queue port (package
github.com/evcorehq/ocppqueue, [ADR
0043](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0043-queue-drivers.md)).
A gateway message names the operator of the station by its slug, and the hub
passes it to the [Server] of that operator ([ADR
0040](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0040-operators.md)).
It refuses a station of an unknown operator with HTTP 404. The hub also ends the
connections of a gateway node that is gone, which it knows from the heartbeats
in a [Nodes] store.

The queue hands out one message of a station at a time. So what changes a
station goes through it, also what another instance of the core wants:
[Server.Post] and [Server.Remove] put work there, any instance does it, and
[Replies] brings the result back. Only [Hub.CheckNodes] ends connections without
a turn, since their gateway node sends nothing any more.

A Server has the stations of one operator, so two operators can use the same
station identity. It:

- answers Connect: it looks the station up in the registry, picks the version
  [Engine] by the first subprotocol the station offered that the core serves
  (OCPP-J 1.6 section 3.2), and sends ConnectResult. It refuses a station with
  HTTP 404 when the registry does not have it, or when the engine does not allow
  its identity;
- closes the older connection when a station connects again, because the newest
  connection wins ([ADR
  0013](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0013-duplicate-connection-newest-wins.md));
- passes each Frame of the open connection to its engine. It drops a Frame of an
  older connection and closes that socket;
- closes a connection that its engine refuses with [ErrRefused];
- tells the engine when the connection closed, or when its gateway node is gone
  or restarted ([ADR
  0030](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0030-gateway-link-recovery-and-contract.md)
  section 5).

Every Frame and Closed carries the station, the connection, the gateway node and
the agreed subprotocol, so a core that lost its routes, for example in a
restart, rebuilds them from the next message ([ADR
0030](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0030-gateway-link-recovery-and-contract.md)
section 4).

The server knows no OCPP message name. It passes raw frames; the version engine
parses them. An engine sends frames back through [Server.Send].

[Telemetry] records a trace for each gateway message, and its wait in the queue
([ADR
0037](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0037-opentelemetry.md)).
The trace comes from the gateway in the traceparent of the message, and goes
back to it with each answer.

The Server keeps the route of each connected station (which gateway node, which
connection, which subprotocol) in a [Routes] store, not in its own memory, so
that any core instance can serve any station ([ADR
0012](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0012-stateless-core.md)).
Package postgres holds the stores of the core program, and [MemoryRoutes] and
[MemoryNodes] are the in-memory stores.

## Example

```go
package main

import (
    "context"
    "fmt"

    "github.com/evcorehq/ocpp/link"
    "github.com/evcorehq/ocppapi/gateway"
    "github.com/evcorehq/ocppcore/registry"
    "github.com/evcorehq/ocppqueue"
    "github.com/evcorehq/ocppqueue/memory"
    "github.com/evcorehq/ocppsecurity"
    "google.golang.org/protobuf/proto"
)

// echoEngine stands in for a version engine. It sends each frame back.
type echoEngine struct {
    server *link.Server
}

func (echoEngine) Allows(string) bool { return true }
func (echoEngine) AllowsProfile(
    context.Context, link.Conn, ocppsecurity.Profile,
) bool {
    return true
}
func (echoEngine) Open(context.Context, link.Conn) error { return nil }
func (echoEngine) Closed(context.Context, link.Conn, link.Closure) error {
    return nil
}

func (e echoEngine) Frame(
    ctx context.Context,
    conn link.Conn,
    frame link.Frame,
) error {
    err := e.server.Send(ctx, conn, frame.Data)
    if err != nil {
        return fmt.Errorf("echo: %w", err)
    }

    return nil
}

// printAnswer prints a message of the core.
func printAnswer(answer *gateway.CoreMessage) {
    if result := answer.GetConnectResult(); result != nil {
        fmt.Println("accepted", result.GetAccepted().GetSubprotocol())
    } else {
        fmt.Println("send", string(answer.GetSend().GetData()))
    }
}

// answers is how many messages the core sends in ExampleServer.
const answers = 2

// firstFrame is the number of the first frame on a socket.
const firstFrame = 1

// bootID is the boot id of the gateway node in ExampleServer.
const bootID = "019b4000-0000-7000-8000-000000000000"

// readAnswers prints what the core sent to the gateway node "gateway-a".
func readAnswers(ctx context.Context, queue ocppqueue.Queue) {
    node := gateway.NodeDestination("gateway-a", bootID)

    for range answers {
        delivery, _ := queue.Receive(ctx, node)

        var answer gateway.CoreMessage

        _ = proto.Unmarshal(delivery.Message().Body, &answer)
        _ = delivery.Ack(ctx)

        printAnswer(&answer)
    }
}

func main() {
    queue := memory.NewBroker().Open()
    server := &link.Server{
        // No slug: the default operator.
        Operator: "",
        Queue:    queue,
        Replies:  link.NewReplies(queue),
        Work:     nil,
        Registry: &registry.Memory{},
        Routes:   &link.MemoryRoutes{},
        Engines:  map[string]link.Engine{},
        Now:      nil,
    }
    server.Engines["ocpp1.6"] = echoEngine{server: server}

    ctx := context.Background()

    // The registry holds the stations that may connect.
    err := server.Registry.Create(ctx, registry.New("CS001"))
    if err != nil {
        fmt.Println(err)
    }

    // A station asks to connect through the gateway node "gateway-a",
    // then sends a frame on that connection.
    offer := &gateway.Connect{
        Subprotocols:       []string{"ocpp2.0.1", "ocpp1.6"},
        Tls:                false,
        ClientCertificates: nil,
        Authorization:      "",
    }
    connect := &gateway.GatewayMessage{
        OperatorSlug: "",
        Traceparent:  "",
        StationId:    "CS001",
        ConnectionId: "019b4000-0000-7000-8000-000000000001",
        GatewayId:    "gateway-a",
        BootId:       bootID,
        Subprotocol:  "",
        Body:         &gateway.GatewayMessage_Connect{Connect: offer},
    }
    frame := &gateway.GatewayMessage{
        OperatorSlug: "",
        Traceparent:  "",
        StationId:    "CS001",
        ConnectionId: "019b4000-0000-7000-8000-000000000001",
        GatewayId:    "gateway-a",
        BootId:       bootID,
        Subprotocol:  "ocpp1.6",
        Body: &gateway.GatewayMessage_Frame{Frame: &gateway.Frame{
            Data:       []byte(`[2,"19223201","Heartbeat",{}]`),
            ReceivedAt: nil,
            Number:     firstFrame,
        }},
    }

    for _, msg := range []*gateway.GatewayMessage{connect, frame} {
        err := server.Handle(ctx, msg)
        if err != nil {
            fmt.Println(err)
        }
    }

    // The gateway node reads the answers of the core.
    readAnswers(ctx, queue)

}
```

Output:

```text
accepted ocpp1.6
send [2,"19223201","Heartbeat",{}]
```

## Reference

| Name | What it is |
| --- | --- |
| [`Closure`](https://pkg.go.dev/github.com/evcorehq/ocpp/link#Closure) | Closure tells how a connection closed. |
| [`Conn`](https://pkg.go.dev/github.com/evcorehq/ocpp/link#Conn) | Conn names one open connection of a station: the socket that a gateway node holds, and the subprotocol agreed for it. |
| [`Engine`](https://pkg.go.dev/github.com/evcorehq/ocpp/link#Engine) | Engine is a version engine, as the core sees it: it takes the raw frames of the connections whose subprotocol it serves. |
| [`Failure`](https://pkg.go.dev/github.com/evcorehq/ocpp/link#Failure) | Failure is a message whose handling failed. |
| [`Frame`](https://pkg.go.dev/github.com/evcorehq/ocpp/link#Frame) | Frame is one text frame that a station sent. |
| [`Hub`](https://pkg.go.dev/github.com/evcorehq/ocpp/link#Hub) | Hub takes the messages of all gateway nodes from the queue and gives each one to the Server of its operator (docs/adr/0040). |
| [`Link`](https://pkg.go.dev/github.com/evcorehq/ocpp/link#Link) | Link is the last connection of a station that the core knows: open, or closed (docs/adr/0030 section 4). |
| [`MemoryNodes`](https://pkg.go.dev/github.com/evcorehq/ocpp/link#MemoryNodes) | MemoryNodes is a Nodes store in memory, for tests and for projects that embed the engine. |
| [`MemoryRoutes`](https://pkg.go.dev/github.com/evcorehq/ocpp/link#MemoryRoutes) | MemoryRoutes is a Routes store in memory, for tests and for projects that embed the engine. |
| [`Node`](https://pkg.go.dev/github.com/evcorehq/ocpp/link#Node) | Node is a gateway node, as its last heartbeat shows it. |
| [`Nodes`](https://pkg.go.dev/github.com/evcorehq/ocpp/link#Nodes) | Nodes keeps the last heartbeat of each gateway node, for all operators. |
| [`Operators`](https://pkg.go.dev/github.com/evcorehq/ocpp/link#Operators) | Operators finds the operators that a Hub serves. |
| [`Replies`](https://pkg.go.dev/github.com/evcorehq/ocpp/link#Replies) | Replies brings the result of work back to the core instance that waits for it. |
| [`NewReplies`](https://pkg.go.dev/github.com/evcorehq/ocpp/link#NewReplies) | NewReplies returns the Replies of one core instance. |
| [`Routes`](https://pkg.go.dev/github.com/evcorehq/ocpp/link#Routes) | Routes keeps the last connection of each station of one operator, open or closed. |
| [`Server`](https://pkg.go.dev/github.com/evcorehq/ocpp/link#Server) | Server is the core side of the gateway contract. |
| [`Telemetry`](https://pkg.go.dev/github.com/evcorehq/ocpp/link#Telemetry) | Telemetry records what a Hub does with OpenTelemetry (docs/adr/0037). |
| [`NewTelemetry`](https://pkg.go.dev/github.com/evcorehq/ocpp/link#NewTelemetry) | NewTelemetry returns the Telemetry of a Hub on the providers of the program. |
| [`NodeTimeout`](https://pkg.go.dev/github.com/evcorehq/ocpp/link#NodeTimeout) | NodeTimeout is how long a gateway node may go without a heartbeat before the core takes it for gone: three missed beats of 10 seconds (docs/adr/0030 section 5). |
| [`ErrBadMessage`](https://pkg.go.dev/github.com/evcorehq/ocpp/link#ErrBadMessage) | ErrBadMessage reports a gateway message that breaks the gateway contract, or that comes too late. |
| [`ErrOffline`](https://pkg.go.dev/github.com/evcorehq/ocpp/link#ErrOffline) | ErrOffline reports that a station has no open connection. |
| [`ErrRefused`](https://pkg.go.dev/github.com/evcorehq/ocpp/link#ErrRefused) | ErrRefused reports that a station may not keep its connection. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp/link).
This package is part of [`ocpp`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Engine]: https://pkg.go.dev/github.com/evcorehq/ocpp/link#Engine
[ErrRefused]: https://pkg.go.dev/github.com/evcorehq/ocpp/link#ErrRefused
[Hub.CheckNodes]: https://pkg.go.dev/github.com/evcorehq/ocpp/link#Hub.CheckNodes
[Hub]: https://pkg.go.dev/github.com/evcorehq/ocpp/link#Hub
[MemoryNodes]: https://pkg.go.dev/github.com/evcorehq/ocpp/link#MemoryNodes
[MemoryRoutes]: https://pkg.go.dev/github.com/evcorehq/ocpp/link#MemoryRoutes
[Nodes]: https://pkg.go.dev/github.com/evcorehq/ocpp/link#Nodes
[Replies]: https://pkg.go.dev/github.com/evcorehq/ocpp/link#Replies
[Routes]: https://pkg.go.dev/github.com/evcorehq/ocpp/link#Routes
[Server.Post]: https://pkg.go.dev/github.com/evcorehq/ocpp/link#Server.Post
[Server.Remove]: https://pkg.go.dev/github.com/evcorehq/ocpp/link#Server.Remove
[Server.Send]: https://pkg.go.dev/github.com/evcorehq/ocpp/link#Server.Send
[Server]: https://pkg.go.dev/github.com/evcorehq/ocpp/link#Server
[Telemetry]: https://pkg.go.dev/github.com/evcorehq/ocpp/link#Telemetry
