# decider

```go
import "github.com/evcorehq/ocpp/grpc16/decider"
```

Package decider is the Decider client of OCPP 1.6. [Client] implements the
Decider port, package [github.com/evcorehq/ocpp16/decider], by calling the
DeciderService of the CSMS over gRPC, defined in
[github.com/evcorehq/ocppapi/ocpp16/decider] ([ADR
0016](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0016-decider-is-a-csms-service.md)).

The client converts each .req to its proto request, and each proto answer back
to the ocpp16messages and ocpp16types values, checked against the spec. It
returns an error when the CSMS gives no answer: the call fails, ctx ends, or the
answer breaks a rule of the spec ([ErrInvalidAnswer]). The caller then sends the
spec fallback ([ADR
0017](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0017-decider-fallback-per-message.md)).
The client itself never invents an answer, sets no deadline and retries nothing:
the caller gives ctx a deadline below the Charge Point's own timeout.

## Example

The engine connects to the CSMS's Decider service and uses the Client as its
Decider port. Each call then gets a deadline from the caller, below the Charge
Point's own timeout (ADR 0017).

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

var csms port.Decider = decider.NewClient(conn, time.Now)

fmt.Printf("%T\n", csms)
```

Output:

```text
*decider.Client
```

## Reference

| Name | What it is |
| --- | --- |
| [`Client`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/decider#Client) | Client calls the DeciderService of a CSMS. |
| [`NewClient`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/decider#NewClient) | NewClient returns a Client that calls the DeciderService over conn, for example a grpc.ClientConn. |
| [`ErrInvalidAnswer`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/decider#ErrInvalidAnswer) | ErrInvalidAnswer is returned when the CSMS answers, but the answer breaks a rule of the spec, for example a RegistrationStatus that is not a spec value. |
| [`ErrNoIdTag`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/decider#ErrNoIdTag) | ErrNoIdTag is returned by Client.StopTransaction when the StopTransaction.req has no idTag: then there is nothing to decide, and the engine sends StopTransaction.conf without idTagInfo (OCPP 1.6, section 6.50). |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/decider).
This package is part of [`ocpp`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Client]: https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/decider#Client
[ErrInvalidAnswer]: https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/decider#ErrInvalidAnswer
[github.com/evcorehq/ocpp16/decider]: https://pkg.go.dev/github.com/evcorehq/ocpp16/decider
[github.com/evcorehq/ocppapi/ocpp16/decider]: https://pkg.go.dev/github.com/evcorehq/ocppapi/ocpp16/decider
