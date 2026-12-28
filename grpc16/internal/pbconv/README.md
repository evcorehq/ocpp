# grpc16/internal/pbconv

Package `pbconv` converts between the values of
[ocpp16types](https://github.com/evcorehq/ocpp16types) and the proto messages of
[ocppapi](https://github.com/evcorehq/ocppapi).

| Direction | Checks |
| --- | --- |
| Proto to OCPP | Every value, with the constructors of ocpp16types. A value that breaks the spec becomes an error that names the field |
| OCPP to proto | Nothing: the value is already checked |

The proto enums have `UNSPECIFIED` as 0 and then the values in the order of the
spec. So number `n` is the value at index `n-1` of the list of the spec, and one
generic function converts them all.

[Back to ocpp](../../../README.md)
