// Package data serves the Data API of OCPP 2.0.1 over gRPC: the DataService
// of [github.com/evcorehq/ocppapi/ocpp201/data].
//
// [Server] reads the state that the engine stored through the [Reader] port,
// and changes nothing. GetChargingStation gives the last boot, the status of
// each connector and the newest meter values of each EVSE. GetTransaction
// gives one transaction with its events, ListTransactions the transactions of
// a Charging Station, the newest first, and ListVariables its device model.
//
// Package memstore of ocpp201 implements the port in memory, and package
// postgres of this module on PostgreSQL.
package data
