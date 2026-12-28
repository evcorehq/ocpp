# command

```go
import "github.com/evcorehq/ocpp/grpc16/command"
```

Package command is the Command API server of OCPP 1.6. [Server] implements the
CommandService of [github.com/evcorehq/ocppapi/ocpp16/command]: one RPC per
operation that the Central System initiates (OCPP 1.6, chapter 5), and the seven
of the OCPP 1.6 Security Whitepaper: CertificateSigned, DeleteCertificate,
ExtendedTriggerMessage, GetInstalledCertificateIds, GetLog, InstallCertificate
and SignedUpdateFirmware.

For each RPC the server builds the .req with its ocpp16messages constructor,
turns it into an OCPP-J Call with package outbound, and hands the Call to a
[Caller]: the port that the core implements to send a Call on the Charge Point's
session and wait for its answer. The server reads the CALLRESULT as the .conf of
that operation and returns it as typed data.

The package reference also explains:

- [Errors](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/command#hdr-Errors)

## Example

The core serves the CommandService of OCPP 1.6 on its API listener. The Caller
it passes sends each Call on the Charge Point's open session and returns the
answer.

```go
var caller command.Caller // the core's sessions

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
| [`Caller`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/command#Caller) | Caller sends a Call to a connected Charge Point and waits for its answer. |
| [`Server`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/command#Server) | Server is the CommandService of OCPP 1.6. |
| [`NewServer`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/command#NewServer) | NewServer returns a Server that sends each command through caller. |
| [`ErrInvalidCall`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/command#ErrInvalidCall) | ErrInvalidCall is the error a Caller returns when it refuses to send the Call, because a value in it breaks the spec. |
| [`ErrNoAnswer`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/command#ErrNoAnswer) | ErrNoAnswer is the error a Caller returns when the Charge Point sent no answer within the session's own timeout (OCPP-J 1.6, section 4.1.1). |
| [`ErrNotConnected`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/command#ErrNotConnected) | ErrNotConnected is the error a Caller returns when the Charge Point has no open connection. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/command).
This package is part of [`ocpp`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Caller]: https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/command#Caller
[Server]: https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/command#Server
[github.com/evcorehq/ocppapi/ocpp16/command]: https://pkg.go.dev/github.com/evcorehq/ocppapi/ocpp16/command
