# examples/csms201

A whole CSMS for OCPP 2.0.1 in one process, without a database, a gateway or a
queue. Read it to see how the packages fit together, or copy it to start your
own.

```sh
go run github.com/evcorehq/ocpp/examples/csms201@latest
```

Then connect a Charging Station to `ws://localhost:9000/CS001` with the
subprotocol `ocpp2.0.1`. The flag `-listen` changes the address.

| File | What it holds | To make it yours |
| --- | --- | --- |
| `main.go` | Starts the program | |
| `server.go` | Accepts the WebSocket and gives each frame to a [`session.Runner`](../../session) | Add TLS and check the password |
| `decider.go` | The business answers: it accepts every Charging Station and every IdToken | Put your own answers here |

**Do not open it to the internet as it is.** It checks no password, has no TLS,
and forgets everything when it stops. To keep the data, replace `memstore` with
a store of your own, and check that store with
[`storetest`](https://github.com/evcorehq/ocppcore/tree/main/storetest).

The full engine of this repository has all of that. This example is for a
program that wants OCPP inside it.

[Back to ocpp](../../README.md)
