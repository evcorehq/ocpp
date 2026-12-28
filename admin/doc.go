// Package admin serves the Administration API of the engine (ocppapi, package
// admin): the stations that may connect, with the security profile and the
// password of each. Every OCPP version shares it ([ADR 0015]).
//
// [Server] checks each request, keeps the stations in the registry
// ([registry.Store]) and asks the gateway link which of them are connected.
//
// [Server] serves the stations of one operator, so an engine has one for each
// ([ADR 0040]). [OperatorServer] manages the operators themselves, in an
// [operator.Store].
//
// The API never returns a password that the caller gave. It returns one that
// the engine made, once: the engine keeps only a salted hash (OCPP 1.6 Security
// Whitepaper, A01.FR.08). The same goes for the API token of an operator.
//
// [ADR 0015]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0015-command-api-per-version.md
// [ADR 0040]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0040-operators.md
package admin
