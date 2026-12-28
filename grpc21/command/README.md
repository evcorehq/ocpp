# grpc21/command

[![Go Reference](https://pkg.go.dev/badge/github.com/evcorehq/ocpp/grpc21/command.svg)](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc21/command)

Package `command` serves the Command API of OCPP 2.1: one RPC for each message
that the CSMS sends to a Charging Station. It checks the request against the
spec, sends the CALL and returns the answer as typed data.

## Use it

```go
pb.RegisterCommandServiceServer(server, command.NewServer(caller))
```

`Caller` is the one port: it sends a CALL to a Charging Station and waits for
the answer. The core puts a [`session.Runner`](../../session) behind it. The
error that your `Caller` returns selects the gRPC status:

| Error of the `Caller` | gRPC status | Meaning |
| --- | --- | --- |
| `ErrInvalidCall` | `InvalidArgument` | The spec does not allow the CALL. Nothing was sent |
| `ErrNotAccepted` | `FailedPrecondition` | The CSMS has not accepted the station |
| `ErrNotConnected` | `Unavailable` | Nothing was sent, and nothing is kept |
| `ErrNoAnswer` | `DeadlineExceeded` | The station may have run the command |

A CALLERROR of the station gives `Aborted`, with its code in a `CallError`
detail.

## Files

| File | Commands |
| --- | --- |
| `authorization.go` | CancelReservation, ClearCache, GetLocalListVersion, ReserveNow, SendLocalList |
| `battery.go` | RequestBatterySwap |
| `charging.go` | AFRRSignal, ClearChargingProfile, GetChargingProfiles, GetCompositeSchedule, NotifyAllowedEnergyTransfer, SetChargingProfile, UpdateDynamicSchedule, UsePriorityCharging |
| `control.go` | ChangeAvailability, GetTransactionStatus, RequestStartTransaction, RequestStopTransaction, TriggerMessage, UnlockConnector |
| `der.go` | ClearDERControl, GetDERControl, SetDERControl |
| `display.go` | ClearDisplayMessage, CostUpdated, DataTransfer, GetDisplayMessages, SetDisplayMessage |
| `maintenance.go` | ClearVariableMonitoring, CustomerInformation, GetLog, GetMonitoringReport, SetMonitoringBase, SetMonitoringLevel, SetVariableMonitoring, UpdateFirmware |
| `provisioning.go` | GetBaseReport, GetReport, GetVariables, Reset, SetNetworkProfile, SetVariables |
| `security.go` | CertificateSigned, DeleteCertificate, GetInstalledCertificateIds, InstallCertificate |
| `stream.go` | AdjustPeriodicEventStream, GetPeriodicEventStream |
| `tariff.go` | ChangeTransactionTariff, ClearTariffs, GetTariffs, SetDefaultTariff |

[Back to ocpp](../../README.md)
