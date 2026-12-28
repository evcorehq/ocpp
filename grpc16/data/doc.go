// Package data serves the Data API of OCPP 1.6 over gRPC: the DataService of
// github.com/evcorehq/ocppapi/ocpp16/data.
//
// [Server] reads the state that the engine stored through the [Reader] port,
// and changes nothing. GetChargePoint gives the last BootNotification, and
// the last StatusNotification and meter value of each connector.
// GetTransaction gives one transaction with its meter values, and
// ListTransactions the transactions of a Charge Point, the newest first.
//
// Package memstore of ocpp16 implements the port in memory, and package
// postgres of this module on PostgreSQL.
package data
