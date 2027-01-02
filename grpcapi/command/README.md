# command

```go
import "github.com/evcorehq/ocpp/grpcapi/command"
```

Package command is the Command API of the engine: [Server] implements the
CommandService defined in [github.com/evcorehq/ocppapi/command] ([ADR
0044](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0044-one-api-for-every-version.md)).

Each method sends one command to a connected station. The CSMS writes the
request once, with the names and the values of OCPP 2.1. The Server asks the
[Caller] which OCPP version the station speaks, and
[github.com/evcorehq/ocppapi/translate] gives the message of that version. The
message library of the version then checks the CALL and the CALLRESULT. The
field exchange of the response shows both as they went over the wire.

The Server sends nothing on its own, and it never guesses: a command, a field or
a value that the version of the station does not have is an error.

The package reference also explains:

- [Errors](https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/command#hdr-Errors)

## Example

The core serves the CommandService. The Caller sends each CALL on the open
session of the station and returns the answer.

```go
var caller command.Caller // the sessions of the core

server := grpc.NewServer()
pb.RegisterCommandServiceServer(server, command.NewServer(caller))

name := pb.CommandService_ServiceDesc.ServiceName
_, served := server.GetServiceInfo()[name]
fmt.Println(served)
```

Output:

```text
true
```

## Reference

| Name | What it is |
| --- | --- |
| [`Caller`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/command#Caller) | Caller sends a CALL to a connected station and waits for its answer. |
| [`Server`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/command#Server) | Server is the CommandService: one method for each command, for the stations of every OCPP version. |
| [`NewServer`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/command#NewServer) | NewServer returns a Server that sends each command through caller. |
| [`ErrNotConnected`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/command#ErrNotConnected) | ErrNotConnected is the error a Caller returns when the station has no open connection. |
| [`ErrNotSent`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/command#ErrNotSent) | ErrNotSent is the error a Caller returns when the CALL had no turn on the connection in time, because an earlier one waits for its answer (OCPP-J section 4.1.1). |
| [`ErrNoAnswer`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/command#ErrNoAnswer) | ErrNoAnswer is the error a Caller returns when the station sent no answer in time (OCPP-J section 4.1.1), or its connection closed before it answered. |
| [`ErrInvalidAnswer`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/command#ErrInvalidAnswer) | ErrInvalidAnswer is the error a Caller returns when the answer of the station is no valid OCPP-J message (OCPP-J section 4.2). |
| [`ErrInvalidCall`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/command#ErrInvalidCall) | ErrInvalidCall is the error a Caller returns when it refuses to send the CALL, because a value in it breaks the spec. |
| [`ErrNotAccepted`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/command#ErrNotAccepted) | ErrNotAccepted is the error a Caller returns when it refuses to send the CALL, because the CSMS has not accepted the station (OCPP 2.0.1 and 2.1, B02.FR.05 and B03.FR.03). |
| [`ErrAlreadyAccepted`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/command#ErrAlreadyAccepted) | ErrAlreadyAccepted is the error a Caller returns when it refuses to ask for a BootNotification.req, because the CSMS has accepted the station (OCPP 1.6 errata v4.0, item 3.40). |
| [`ErrTooManyPasswords`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/command#ErrTooManyPasswords) | ErrTooManyPasswords is the error a Caller returns when it refuses to send a new password, because the station has not answered the last ones. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/command).
This package is part of [`ocpp`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Caller]: https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/command#Caller
[Server]: https://pkg.go.dev/github.com/evcorehq/ocpp/grpcapi/command#Server
[github.com/evcorehq/ocppapi/command]: https://pkg.go.dev/github.com/evcorehq/ocppapi/command
[github.com/evcorehq/ocppapi/translate]: https://pkg.go.dev/github.com/evcorehq/ocppapi/translate
