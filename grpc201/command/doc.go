// Package command is the Command API of OCPP 2.0.1: [Server] implements the
// CommandService defined in [github.com/evcorehq/ocppapi/ocpp201/command] ([ADR
// 0014] and [ADR 0015]).
//
// Each operation sends one message of the CSMS to a connected Charging Station.
// The Server checks the request against the spec, sends the CALL through the
// [Caller] port, checks the CALLRESULT and returns it as typed data. It sends
// nothing on its own.
//
// # Errors
//
// The server answers with these gRPC status codes:
//
//   - InvalidArgument: the request breaks a rule of the spec, or names no
//     station, or the Caller returned [ErrInvalidCall]. Nothing was sent.
//   - FailedPrecondition: the Caller returned [ErrNotAccepted]. Nothing was
//     sent.
//   - Unavailable: the Caller returned [ErrNotConnected]. Nothing was sent, and
//     nothing is kept for later.
//   - DeadlineExceeded: the Caller returned [ErrNoAnswer], or ctx ended before
//     the Charging Station answered. The station may have run the command.
//   - Canceled: ctx was canceled before the Charging Station answered.
//   - Aborted: the Charging Station answered with a CALLERROR (Part 4, section
//     4.2.3). The status carries a CallError detail of ocppapi.
//   - Internal: the Charging Station's CALLRESULT breaks the spec, or the
//     Caller failed in another way.
//
// [ADR 0014]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0014-apis-in-proto.md
// [ADR 0015]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0015-command-api-per-version.md
package command
