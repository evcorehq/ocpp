# link

[![Go Reference](https://pkg.go.dev/badge/github.com/evcorehq/ocpp/link.svg)](https://pkg.go.dev/github.com/evcorehq/ocpp/link)

Package `link` is the core side of the link to the gateway. The gateway holds
the WebSockets and moves text. This package decides who may connect, finds the
right engine and sends the answers back. It knows no OCPP message.

## How a message goes through

```text
gateway --> queue --> Hub --(operator)--> Server --(subprotocol)--> Engine
   ^                                        |                          |
   +------------------ queue <--------------+--------- Send <----------+
```

| Type | Job |
| --- | --- |
| `Hub` | Takes the messages of all gateway nodes, and ends the connections of a node that is gone |
| `Server` | The stations of one operator: it accepts or refuses a connection, and the newest connection wins |
| `Engine` | The port to the OCPP side. The core puts a [`session.Runner`](../session) behind it |
| `Routes`, `Nodes` | The stores: where each station is connected, and which nodes are alive. `MemoryRoutes` and `MemoryNodes` keep them in memory |
| `Replies` | Brings the result of work back to the instance that asked for it |

## The order of a station

The queue gives out one message of a station at a time. So all that changes a
station goes through the queue, also a command of the CSMS that comes in at
another instance: `Server.Post` puts it there, and the `Server.Work` of any
instance does it. The package needs no lock ([ADR
0043](../docs/adr/0043-queue-drivers.md)).

The queue delivers at least once, so an `Engine` must be able to get the same
input twice.

## Files

| File | What it holds |
| --- | --- |
| `hub.go` | `Hub` and the check of the gateway nodes |
| `server.go` | `Server`: Connect, Frame and Closed of a station |
| `work.go`, `replies.go` | The work between instances |
| `link.go` | `Conn`, `Frame`, `Closure`, `Engine` and the errors |
| `routes.go`, `nodes.go` | The store ports, with their version in memory |
| `telemetry.go` | The traces and the metrics |

[`example_functional_test.go`](example_functional_test.go) connects a station
without a gateway.

[Back to ocpp](../README.md)
