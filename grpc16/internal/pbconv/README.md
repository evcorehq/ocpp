# pbconv

```go
import "github.com/evcorehq/ocpp/grpc16/internal/pbconv"
```

Only this module can import this package.

Package pbconv converts between the OCPP 1.6 values of
github.com/evcorehq/ocpp16types and the proto messages of
github.com/evcorehq/ocppapi/ocpp16/types.

From proto to OCPP it checks every value with the constructors of ocpp16types,
so a value that breaks the spec becomes an error. From OCPP to proto it copies:
the values are already checked.

An enum of ocppapi lists UNSPECIFIED as 0 and then the spec values in the spec's
order, numbered from 1 (ocppapi checks this in its contract test). So a proto
enum number n is the spec value at index n-1 of the spec's list.

## Reference

| Name | What it is |
| --- | --- |
| [`ChargePointErrorCode`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#ChargePointErrorCode) | ChargePointErrorCode returns the proto value of a ChargePointErrorCode (section 7.6). |
| [`ChargePointStatus`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#ChargePointStatus) | ChargePointStatus returns the proto value of a ChargePointStatus (section 7.7). |
| [`ChargingProfile`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#ChargingProfile) | ChargingProfile returns the ChargingProfile of an optional proto ChargingProfile (section 7.8), checked by ocpp16types, or nil when it is not sent. |
| [`ChargingProfilePurpose`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#ChargingProfilePurpose) | ChargingProfilePurpose returns the ChargingProfilePurposeType of an optional proto value (section 7.10), or nil when it is UNSPECIFIED. |
| [`ChargingRateUnit`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#ChargingRateUnit) | ChargingRateUnit returns the ChargingRateUnitType of an optional proto value (section 7.12), or nil when it is UNSPECIFIED. |
| [`ChargingScheduleProto`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#ChargingScheduleProto) | ChargingScheduleProto returns the proto form of an optional ChargingSchedule (section 7.13), or nil. |
| [`DataTransferStatus`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#DataTransferStatus) | DataTransferStatus returns the DataTransferStatus of a proto value (section 7.23). |
| [`DataTransferStatusProto`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#DataTransferStatusProto) | DataTransferStatusProto returns the proto value of a DataTransferStatus (section 7.23). |
| [`DateTime`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#DateTime) | DateTime returns the dateTime of a proto timestamp, checked by ocpp16types.NewDateTime. |
| [`IdTag`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#IdTag) | IdTag returns the text of an IdToken (section 7.28). |
| [`IdTagInfo`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#IdTagInfo) | IdTagInfo returns the IdTagInfo of a proto IdTagInfo (section 7.27), checked by ocpp16types. |
| [`IdTagInfoProto`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#IdTagInfoProto) | IdTagInfoProto returns the proto form of an optional IdTagInfo (section 7.27), or nil. |
| [`IdToken`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#IdToken) | IdToken returns the IdToken of an idTag (section 7.28), checked by ocpp16types. |
| [`Integer`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#Integer) | Integer returns the integer of a proto int32, checked by ocpp16types.NewInteger. |
| [`MeterValue`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#MeterValue) | MeterValue returns the proto form of a MeterValue (section 7.33). |
| [`MeterValues`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#MeterValues) | MeterValues returns the proto form of meter values (section 7.33). |
| [`OptionalDateTime`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#OptionalDateTime) | OptionalDateTime returns nil for an unset timestamp, and the checked dateTime otherwise. |
| [`OptionalIdTag`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#OptionalIdTag) | OptionalIdTag returns the text of an optional IdToken (section 7.28), or nil. |
| [`OptionalIdToken`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#OptionalIdToken) | OptionalIdToken returns nil for an unset idTag, and the checked IdToken otherwise. |
| [`OptionalInt32`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#OptionalInt32) | OptionalInt32 returns the number of an optional integer, or nil. |
| [`OptionalInteger`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#OptionalInteger) | OptionalInteger returns nil for an unset proto int32, and the checked Integer otherwise. |
| [`OptionalProtoValue`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#OptionalProtoValue) | OptionalProtoValue returns UNSPECIFIED for nil, and the proto enum number otherwise. |
| [`OptionalSpecValue`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#OptionalSpecValue) | OptionalSpecValue returns nil for UNSPECIFIED, and the spec value otherwise. |
| [`OptionalText`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#OptionalText) | OptionalText returns the text of an optional CiString, or nil. |
| [`OptionalTimestamp`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#OptionalTimestamp) | OptionalTimestamp returns the proto form of an optional dateTime, or nil. |
| [`ProtoValue`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#ProtoValue) | ProtoValue returns the proto enum number of a spec value, or UNSPECIFIED when the value is not in the list. |
| [`Reason`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#Reason) | Reason returns the proto value of an optional Reason (section 7.36). |
| [`RegistrationStatus`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#RegistrationStatus) | RegistrationStatus returns the RegistrationStatus of a proto value (section 7.38). |
| [`RegistrationStatusProto`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#RegistrationStatusProto) | RegistrationStatusProto returns the proto value of a RegistrationStatus (section 7.38). |
| [`SpecValue`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#SpecValue) | SpecValue returns the spec value of a proto enum number, from the spec's ordered list of values. |
| [`StartTransaction`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#StartTransaction) | StartTransaction returns the proto form of a StartTransaction.req (section 6.45) with its answer (section 6.46). |
| [`StatusNotification`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#StatusNotification) | StatusNotification returns the proto form of a StatusNotification.req (section 6.47). |
| [`Timestamp`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#Timestamp) | Timestamp returns the proto form of a dateTime. |
| [`ErrUnspecified`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#ErrUnspecified) | ErrUnspecified is returned when a required enum field is UNSPECIFIED or holds a number that is not a spec value. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv).
This package is part of [`ocpp`](../../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
