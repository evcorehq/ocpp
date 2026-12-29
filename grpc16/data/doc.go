// Package data is the part of the Data API for OCPP 1.6: [Source] is the
// [github.com/evcorehq/ocpp/grpcapi/data.Source] of the version.
//
// It reads the state that the engine stored through the [Reader] port,
// and changes nothing. State gives the last BootNotification, and
// the last StatusNotification and meter value of each connector.
// Transaction gives one transaction with its meter values, and
// Transactions the transactions of a Charge Point, the newest first.
//
// Package memstore of ocpp16 implements the port in memory, and package
// postgres of this module on PostgreSQL.
package data
