// Package session runs the OCPP-J sessions of the stations on the CSMS side,
// for every OCPP version: it takes the frames that a station sends, sends the
// CALLs of the CSMS and hands each answer to the caller that waits for it.
//
// The rules of the spec are in package engine of
// github.com/evcorehq/ocppcore. A [Runner] adds what a running program needs
// around them (docs/adr/0042): it loads and saves the session, orders the work
// of each station, writes the frames through a [Sender], and keeps the callers
// of [Runner.Call] waiting.
//
// The Runner keeps the session in an [ocppcore.SessionStore], not in memory,
// so any instance of the program can serve any station. The only state it
// keeps in memory is the list of callers that wait for an answer.
//
// The package imports no database.
package session
