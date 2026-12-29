// Package data is the Data API of the engine: [Server] implements the
// DataService defined in [github.com/evcorehq/ocppapi/data] ([ADR 0014] and
// [ADR 0044]).
//
// The Server reads the state that the engine stored, and changes nothing.
// GetState gives what a station reported last. GetTransaction gives one
// transaction, ListTransactions the transactions of a station, the newest
// first, and ListVariables its device model.
//
// Each OCPP version has its own state, so each one has a [Source]. The packages
// grpc16/data, grpc201/data and grpc21/data have them. The answers keep the
// form of the version in which the station reported. A station can change its
// version, for example with new firmware, and then more than one Source knows
// it.
//
// [ADR 0014]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0014-apis-in-proto.md
// [ADR 0044]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0044-one-api-for-every-version.md
package data
