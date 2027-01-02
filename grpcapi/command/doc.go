// Package command is the Command API of the engine: [Server] implements the
// CommandService defined in [github.com/evcorehq/ocppapi/command] ([ADR 0044]).
//
// Each method sends one command to a connected station. The CSMS writes the
// request once, with the names and the values of OCPP 2.1. The Server asks the
// [Caller] which OCPP version the station speaks, and
// [github.com/evcorehq/ocppapi/translate] gives the message of that version.
// The message library of the version then checks the CALL and the CALLRESULT.
// The field exchange of the response shows both as they went over the wire.
//
// The Server sends nothing on its own, and it never guesses: a command, a field
// or a value that the version of the station does not have is an error.
//
// # Errors
//
// The server answers with these gRPC status codes:
//
//   - InvalidArgument: the request breaks a rule of the spec, or has a field
//     or a value that the version of the station cannot express, or names no
//     station, or the Caller returned [ErrInvalidCall]. Nothing was sent.
//   - FailedPrecondition: the version of the station does not have the
//     command, or the Caller returned [ErrNotAccepted],
//     [ErrAlreadyAccepted] or [ErrTooManyPasswords]. Nothing was sent.
//   - Unavailable: the Caller returned [ErrNotConnected] or [ErrNotSent].
//     Nothing was sent, and nothing is kept for later.
//   - DeadlineExceeded: the Caller returned [ErrNoAnswer], because the station
//     did not answer in time or its connection closed first, or ctx ended
//     before the station answered. The station may have run the command.
//   - Canceled: ctx was canceled before the station answered.
//   - Aborted: the station answered with a CALLERROR (OCPP-J section 4.2.3).
//     The status carries a CallError detail of ocppapi.
//   - Internal: the answer of the station breaks the spec, for example because
//     its results are not those of the request (B05.FR.01) or the Caller
//     returned [ErrInvalidAnswer], or the Caller failed in another way. The
//     station may have run the command.
//
// [ADR 0044]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0044-one-api-for-every-version.md
package command
