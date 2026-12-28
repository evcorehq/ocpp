# grpc21/internal/pbconv

Package `pbconv` converts between the proto messages of
[ocppapi](https://github.com/evcorehq/ocppapi) and the JSON of OCPP 2.1, in both
directions. The protos carry the names of the spec, so one pair of functions,
`ToJSON` and `FromJSON`, converts every message. A new message needs no code
here.

Two options of the protos tell the rest: `spec_value` is the spec name of an
enumeration value, and `encoding` marks a string that holds a decimal or JSON.

The package checks no rule of the spec. The caller checks the JSON with
[ocpp21j](https://github.com/evcorehq/ocpp21j), after `ToJSON` and before
`FromJSON`.

[Back to ocpp](../../../README.md)
