# grpc16/command

[![Go Reference](https://pkg.go.dev/badge/github.com/evcorehq/ocpp/grpc16/command.svg)](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/command)

Package `command` serves the Command API of OCPP 1.6: one RPC for each message
that the Central System sends to a Charge Point. It checks the request against
the spec, sends the CALL and returns the answer as typed data.

## Use it

```go
pb.RegisterCommandServiceServer(server, command.NewServer(caller))
```

`Caller` is the one port: it sends a CALL to a Charge Point and waits for the
answer. The core puts a [`session.Runner`](../../session) behind it. The error
that your `Caller` returns selects the gRPC status:

| Error of the `Caller` | gRPC status | Meaning |
| --- | --- | --- |
| `ErrInvalidCall` | `InvalidArgument` | The spec does not allow the CALL. Nothing was sent |
| `ErrNotConnected` | `Unavailable` | Nothing was sent, and nothing is kept |
| `ErrNoAnswer` | `DeadlineExceeded` | The station may have run the command |

A CALLERROR of the station gives `Aborted`, with its code in a `CallError`
detail.

## Files

| File | Commands |
| --- | --- |
| `certificates.go` | DeleteCertificate, GetInstalledCertificateIds, InstallCertificate |
| `charging.go` | ClearChargingProfile, GetCompositeSchedule, SetChargingProfile |
| `locallist.go` | GetLocalListVersion, SendLocalList |
| `maintenance.go` | GetDiagnostics, TriggerMessage, UpdateFirmware |
| `renewal.go` | CertificateSigned, ExtendedTriggerMessage |
| `reservation.go` | CancelReservation, ReserveNow |
| `server.go` | ChangeAvailability, ChangeConfiguration, ClearCache, DataTransfer, GetConfiguration, RemoteStartTransaction, RemoteStopTransaction, Reset, UnlockConnector |
| `signed.go` | GetLog, SignedUpdateFirmware |

[Back to ocpp](../../README.md)
