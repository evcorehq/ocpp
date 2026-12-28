// Package session21 runs the OCPP-J session of each Charging Station
// connection on the CSMS side: it reads the frames a Charging Station sends,
// answers its CALLs, sends the CALLs of the CSMS and matches their answers.
//
// A [Runner] takes raw text frames and writes raw text frames through a
// [Sender]. It parses each frame with github.com/evcorehq/ocpp21j and keeps
// the session rules of github.com/evcorehq/ocppcore: the CALLs in flight in
// each direction, their timeouts, one CALL of the CSMS on the
// wire at a time, and an answer on the wire before any CALL of the CSMS
// that follows it (Part 4, section 4.1.1). It hands every CALL of
// the Charging Station to a [HandleFunc], which answers it, for example
// dispatch.Dispatcher.HandleCall.
//
// OCPP 2.1 adds two message types. A CALLRESULT of the Charging Station that
// breaks the spec gets a CALLRESULTERROR (Part 2, Generic Requirements,
// FR.06); the Check of the [Config], for example dispatch.CheckResponse, finds
// the fault in its Payload. A SEND goes to a [SendFunc], for
// example dispatch.Dispatcher.HandleSend, and gets no answer (Part 4, section
// 4.2.4).
//
// The Runner keeps the session in an [ocppcore.SessionStore], not in memory,
// so any instance of the program can take the CALLs of any Charging Station.
// The callers of [Runner.Call] wait in memory. The answer to such a CALL must
// reach the Runner that sent it: another Runner drops the answer, and Call
// returns [ErrNoAnswer].
//
// The package knows no message name: it parses the OCPP-J frame, and the
// HandleFunc and the caller of Call deal with the Payload.
package session21
