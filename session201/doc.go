// Package session201 runs the OCPP-J session of each Charging Station
// connection on the CSMS side: it reads the frames a Charging Station sends,
// answers its CALLs, sends the CALLs of the CSMS and matches their answers.
//
// A [Runner] takes raw text frames and writes raw text frames through a
// [Sender]. It parses each frame with github.com/evcorehq/ocpp201j and keeps
// the session rules of github.com/evcorehq/ocppcore: the CALLs in flight in
// each direction, their timeouts, one CALL of the CSMS on the
// wire at a time, and an answer on the wire before any CALL of the CSMS
// that follows it (Part 4, section 4.1.1). It hands every CALL of
// the Charging Station to a [HandleFunc], which answers it, for example
// dispatch.Dispatcher.HandleCall.
//
// The Runner keeps the session in an [ocppcore.SessionStore], not in
// memory, so any instance of the program can serve any Charging Station. The
// only state it keeps in memory is the list of callers of [Runner.Call]
// that wait for an answer.
//
// The package knows no message name: it parses the OCPP-J frame, and the
// HandleFunc and the caller of Call deal with the Payload.
package session201
