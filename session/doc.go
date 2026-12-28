// Package session runs the OCPP-J sessions of the stations on the CSMS side,
// for every OCPP version: it takes the frames that a station sends, sends the
// CALLs of the CSMS and hands each answer to the caller that waits for it.
//
// The rules of the spec are in package engine of github.com/evcorehq/ocppcore.
// A [Runner] adds what a running program needs around them ([ADR 0042]): it
// loads and saves the session, orders the work of each station, writes the
// frames through a [Sender], and gives each answer to the caller of
// [Runner.Call].
//
// The Runner keeps the session in an [ocppcore.SessionStore], not in memory, so
// any instance of the program can serve any station. Several instances need an
// [Exchange]: it brings a CALL to the instance that works on the station, and
// the answer back to the instance that has the caller. Without one, the Runner
// serves a program with one instance.
//
// The package imports no database.
//
// [ADR 0042]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0042-spec-rules-in-ocppcore.md
package session
