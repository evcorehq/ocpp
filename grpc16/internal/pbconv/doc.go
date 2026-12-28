// Package pbconv converts between the OCPP 1.6 values of
// github.com/evcorehq/ocpp16types and the proto messages of
// github.com/evcorehq/ocppapi/ocpp16/types.
//
// From proto to OCPP it checks every value with the constructors of
// ocpp16types, so a value that breaks the spec becomes an error. From OCPP to
// proto it copies: the values are already checked.
//
// An enum of ocppapi lists UNSPECIFIED as 0 and then the spec values in the
// spec's order, numbered from 1 (ocppapi checks this in its contract test).
// So a proto enum number n is the spec value at index n-1 of the spec's list.
package pbconv
