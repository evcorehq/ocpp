// Package session16 runs the OCPP-J session of each Charge Point connection
// on the Central System side: it reads the frames a Charge Point sends,
// answers its CALLs, sends the CALLs of the Central System and matches
// their answers.
//
// A [Runner] takes raw text frames and writes raw text frames through a
// [Sender]. It parses each frame with github.com/evcorehq/ocpp16j and keeps
// the session rules of github.com/evcorehq/ocppcore: the CALLs in flight in
// each direction, their timeouts, one CALL of the Central System on the
// wire at a time, and an answer on the wire before any CALL of the Central
// System that follows it (OCPP-J 1.6 section 4.1.1). It hands every CALL of
// the Charge Point to a [HandleFunc], which answers it, for example
// dispatch.Dispatcher.HandleCall.
//
// The Runner keeps the session in an [ocppcore.SessionStore], not in
// memory, so any instance of the program can serve any Charge Point. The
// only state it keeps in memory is the list of callers of [Runner.Call]
// that wait for an answer.
//
// The package knows no message name: it parses the OCPP-J frame, and the
// HandleFunc and the caller of Call deal with the Payload.
package session16
