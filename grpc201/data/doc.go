// Package data is the part of the Data API for OCPP 2.0.1: [Source] is the
// [github.com/evcorehq/ocpp/grpcapi/data.DeviceModel] of the version.
//
// It reads the state that the engine stored through the [Reader] port, and
// changes nothing. State gives the last boot, the status of each connector and
// the newest meter values of each EVSE. Transaction gives one transaction with
// its events, Transactions the transactions of a Charging Station, the newest
// first, and Variables its device model.
//
// Package memstore of ocpp201 implements the port in memory, and package
// postgres of this module on PostgreSQL.
package data
