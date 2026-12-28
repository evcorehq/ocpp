// Package decider is the Decider client of OCPP 1.6. [Client] implements the
// Decider port, package [github.com/evcorehq/ocpp16/decider], by calling the
// DeciderService of the CSMS over gRPC, defined in
// [github.com/evcorehq/ocppapi/ocpp16/decider] ([ADR 0016]).
//
// The client converts each .req to its proto request, and each proto answer
// back to the ocpp16messages and ocpp16types values, checked against the spec.
// It returns an error when the CSMS gives no answer: the call fails, ctx ends,
// or the answer breaks a rule of the spec ([ErrInvalidAnswer]). The caller then
// sends the spec fallback ([ADR 0017]). The client itself never invents an
// answer, sets no deadline and retries nothing: the caller gives ctx a deadline
// below the Charge Point's own timeout.
//
// [ADR 0016]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0016-decider-is-a-csms-service.md
// [ADR 0017]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0017-decider-fallback-per-message.md
package decider
