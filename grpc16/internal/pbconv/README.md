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

Each value of an enum of ocppapi has the text of the spec in the option
spec_value. [SpecValue] and [ProtoValue] use it. UNSPECIFIED has none.

## Reference

| Name | What it is |
| --- | --- |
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
| [`OptionalProtoValue`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#OptionalProtoValue) | OptionalProtoValue returns UNSPECIFIED for nil, and the proto enum value otherwise. |
| [`OptionalText`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#OptionalText) | OptionalText returns the text of an optional CiString, or nil. |
| [`OptionalTimestamp`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#OptionalTimestamp) | OptionalTimestamp returns the proto form of an optional dateTime, or nil. |
| [`ProtoValue`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#ProtoValue) | ProtoValue returns the proto enum value with the spec value, or UNSPECIFIED when there is none. |
| [`Reason`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#Reason) | Reason returns the proto value of an optional Reason (section 7.36). |
| [`SpecValue`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#SpecValue) | SpecValue returns the spec value of a proto enum value: its option spec_value. |
| [`StartTransaction`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#StartTransaction) | StartTransaction returns the proto form of a StartTransaction.req (section 6.45) with its answer (section 6.46). |
| [`StatusNotification`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#StatusNotification) | StatusNotification returns the proto form of a StatusNotification.req (section 6.47). |
| [`Timestamp`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#Timestamp) | Timestamp returns the proto form of a dateTime. |
| [`ErrUnspecified`](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#ErrUnspecified) | ErrUnspecified is returned when a required enum field is UNSPECIFIED or holds a number that is not a spec value. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv).
This package is part of [`ocpp`](../../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[ProtoValue]: https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#ProtoValue
[SpecValue]: https://pkg.go.dev/github.com/evcorehq/ocpp/grpc16/internal/pbconv#SpecValue
