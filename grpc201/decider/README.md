# decider

```go
import "github.com/evcorehq/ocpp/grpc201/decider"
```

Package decider is the Decider client of OCPP 2.0.1. [Client] implements the
Decider port, package [github.com/evcorehq/ocpp201/decider], by calling the
DeciderService of the CSMS over gRPC, defined in
[github.com/evcorehq/ocppapi/ocpp201/decider] ([ADR
0016](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0016-decider-is-a-csms-service.md)).

The client converts each request to its proto, and each proto answer back to the
values of ocpp201messages, checked against the spec. It returns an error when
the CSMS gives no answer: the call fails, ctx ends, or the answer breaks a rule
of the spec ([ErrInvalidAnswer]). The caller then sends the spec fallback ([ADR
0017](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0017-decider-fallback-per-message.md)).
The client itself never invents an answer, sets no deadline and retries nothing:
the caller gives ctx a deadline below the Charging Station's own timeout.

## Example

The engine connects to the DeciderService of the CSMS and uses the Client as its
Decider port.

The connection of the example has no TLS, so it is only for a CSMS inside the
network of the engine. A CSMS outside of it needs TLS and a token (ADR 0040).

```go
conn, err := grpc.NewClient(
    "csms.example:50051",
    grpc.WithTransportCredentials(insecure.NewCredentials()),
)
if err != nil {
    fmt.Println(err)

    return
}

defer func() { _ = conn.Close() }()

var csms port.Decider = decider.NewClient(
    pb.NewDeciderServiceClient(conn),
)

fmt.Printf("%T\n", csms)
```

Output:

```text
*decider.Client
```

## Reference

| Name | What it is |
| --- | --- |
| [`Client`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc201/decider#Client) | Client asks the DeciderService of the CSMS. |
| [`NewClient`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc201/decider#NewClient) | NewClient returns a Client that calls service, for example pb.NewDeciderServiceClient(connection). |
| [`ErrInvalidAnswer`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc201/decider#ErrInvalidAnswer) | ErrInvalidAnswer reports an answer of the CSMS that breaks a rule of the spec. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc201/decider).
This package is part of [`ocpp`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Client]: https://pkg.go.dev/github.com/evcorehq/ocpp/grpc201/decider#Client
[ErrInvalidAnswer]: https://pkg.go.dev/github.com/evcorehq/ocpp/grpc201/decider#ErrInvalidAnswer
[github.com/evcorehq/ocpp201/decider]: https://pkg.go.dev/github.com/evcorehq/ocpp201/decider
[github.com/evcorehq/ocppapi/ocpp201/decider]: https://pkg.go.dev/github.com/evcorehq/ocppapi/ocpp201/decider
