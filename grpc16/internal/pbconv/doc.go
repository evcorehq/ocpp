// Package pbconv converts between the OCPP 1.6 values of
// github.com/evcorehq/ocpp16types and the proto messages of
// github.com/evcorehq/ocppapi/ocpp16/types.
//
// From proto to OCPP it checks every value with the constructors of
// ocpp16types, so a value that breaks the spec becomes an error. From OCPP to
// proto it copies: the values are already checked.
//
// Each value of an enum of ocppapi has the text of the spec in the option
// spec_value. [SpecValue] and [ProtoValue] use it. UNSPECIFIED has none.
package pbconv
