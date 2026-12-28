// Package command is the Command API server of OCPP 1.6. [Server]
// implements the CommandService of
// [github.com/evcorehq/ocppapi/ocpp16/command]: one RPC per operation that
// the Central System initiates (OCPP 1.6, chapter 5), and the seven of the
// OCPP 1.6 Security Whitepaper: CertificateSigned, DeleteCertificate,
// ExtendedTriggerMessage, GetInstalledCertificateIds, GetLog,
// InstallCertificate and SignedUpdateFirmware.
//
// For each RPC the server builds the .req with its ocpp16messages
// constructor, turns it into an OCPP-J Call with package outbound, and hands
// the Call to a [Caller]: the port that the core implements to send a Call
// on the Charge Point's session and wait for its answer. The server reads
// the CALLRESULT as the .conf of that operation and returns it as typed
// data.
//
// # Errors
//
// The server answers with these gRPC status codes:
//
//   - InvalidArgument: the request breaks a rule of the spec, or names no
//     station, or the Caller returned [ErrInvalidCall]. Nothing was sent.
//   - Unavailable: the Caller returned [ErrNotConnected]. Nothing was sent,
//     and nothing is kept for later.
//   - DeadlineExceeded: the Caller returned [ErrNoAnswer], or ctx ended
//     before the Charge Point answered. The Charge Point may have run the
//     command.
//   - Canceled: ctx was canceled before the Charge Point answered.
//   - Aborted: the Charge Point answered with a CALLERROR (OCPP-J 1.6,
//     section 4.2.3). The status carries a CallError detail of ocppapi.
//   - Internal: the Charge Point's CALLRESULT breaks the spec, or the Caller
//     failed in another way.
package command
