package session

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/evcorehq/ocppcore"
	"github.com/evcorehq/ocppcore/engine"
	"github.com/evcorehq/ocppcore/registry"
)

// Exchange joins the instances of a program that serve the same stations. One
// instance has the caller of [Runner.Call], and another one can have the frames
// of the station. An implementation is safe for concurrent use.
type Exchange interface {
	// Post gives work to the [Runner.Work] of one instance, after the frames
	// of the station that arrived before it, and never while one of them is
	// being handled. So a CALL of the CSMS does not overtake the answer to a
	// CALL of the station (OCPP-J section 4.1.1).
	Post(ctx context.Context, stationID string, work []byte) error
	// Expect returns a new address for one reply to this instance, and the
	// channel that gets it. The caller calls stop when it no longer waits.
	Expect() (address string, reply <-chan []byte, stop func())
	// Reply sends reply to an address that Expect of any instance returned.
	// It is no error when nobody waits there.
	Reply(ctx context.Context, address string, reply []byte) error
}

// work is what an instance posts: a CALL to send, or one to take back. The zero
// work only wakes the session, so that the next CALL goes out when the one
// before it has timed out.
type work struct {
	// ConnectionID is the connection of the station when the caller asked for
	// Frame. Frame goes out only on this one.
	ConnectionID string `json:"connectionId,omitempty"`
	// Until is when the caller of Frame gives up. Later, nobody waits for it.
	Until time.Time `json:"until"`
	// Subprotocol gives the OCPP version of Frame.
	Subprotocol string `json:"subprotocol,omitempty"`
	// Caller is the address of the reply.
	Caller string `json:"caller,omitempty"`
	// Cancel is the message ID of the CALL to take back.
	Cancel string `json:"cancel,omitempty"`
	// Frame is the CALL to send, when Cancel is empty.
	Frame []byte `json:"frame,omitempty"`
}

// isFor reports whether the Frame of w may go out in current.
//
// On another connection than the one that the caller saw, nobody knows whether
// a core has sent the CALL before: the keys of taken messages end with their
// connection. So the CALL does not go out there. A change of a password that it
// carries stays open, because the station can have it.
func (w work) isFor(current ocppcore.Session) bool {
	return w.Subprotocol == current.Subprotocol &&
		w.ConnectionID == current.ConnectionId
}

// reply is what the caller of [Runner.Call] gets: the CALLRESULT or CALLERROR,
// or the fault that ended the wait.
type reply struct {
	// Fault is the text of the error. It is empty for an answer.
	Fault string `json:"fault,omitempty"`
	// Kind names the error that Fault wraps, as in faults.
	Kind string `json:"kind,omitempty"`
	// Frame is the answer of the station.
	Frame []byte `json:"frame,omitempty"`
}

// faults returns the errors that a caller tells apart, by their name in a
// reply.
func faults() map[string]error {
	return map[string]error{
		"offline":            ErrOffline,
		"no_answer":          ErrNoAnswer,
		"not_sent":           ErrNotSent,
		"invalid_answer":     ErrInvalidAnswer,
		"invalid_call":       engine.ErrInvalidCall,
		"not_accepted":       engine.ErrNotAccepted,
		"already_accepted":   engine.ErrAlreadyAccepted,
		"unknown_station":    registry.ErrUnknownStation,
		"too_many_passwords": engine.ErrTooManyPasswords,
	}
}

// remoteError is an error that crossed the Exchange.
type remoteError struct {
	// kind is one of faults, or nil.
	kind error
	text string
}

func (e *remoteError) Error() string { return e.text }
func (e *remoteError) Unwrap() error { return e.kind }

// failed returns the reply for err.
func failed(err error) reply {
	answer := reply{Fault: err.Error(), Kind: "", Frame: nil}

	for name, fault := range faults() {
		if errors.Is(err, fault) {
			answer.Kind = name
		}
	}

	return answer
}

// err returns the error of the reply, or nil for an answer.
func (r reply) err() error {
	if r.Fault == "" {
		return nil
	}

	return &remoteError{kind: faults()[r.Kind], text: r.Fault}
}

// reply sends answer to a caller. An empty address means that nobody waits.
func (r *Runner) reply(
	ctx context.Context,
	caller string,
	answer reply,
) error {
	if caller == "" {
		return nil
	}

	body, err := json.Marshal(answer)
	if err != nil {
		return fmt.Errorf("session: encode reply: %w", err)
	}

	err = r.config.Exchange.Reply(ctx, caller, body)
	if err != nil {
		return fmt.Errorf(wrapSession, err)
	}

	return nil
}

// post gives task to the instance that works on the station.
func (r *Runner) post(ctx context.Context, stationID string, task work) error {
	body, err := json.Marshal(task)
	if err != nil {
		return fmt.Errorf("session: encode work: %w", err)
	}

	err = r.config.Exchange.Post(ctx, stationID, body)
	if err != nil {
		return fmt.Errorf(wrapSession, err)
	}

	return nil
}

// oneReply is the number of replies that a caller waits for.
const oneReply = 1

// local is the Exchange of a program with one instance.
type local struct {
	runner  *Runner
	waiting map[string]chan []byte
	mu      sync.Mutex
}

// Post implements [Exchange]. The Runner orders the work of a station.
func (l *local) Post(
	ctx context.Context,
	stationID string,
	body []byte,
) error {
	return l.runner.Work(ctx, stationID, body)
}

// Expect implements [Exchange].
func (l *local) Expect() (string, <-chan []byte, func()) {
	address := rand.Text()
	channel := make(chan []byte, oneReply)

	l.mu.Lock()
	defer l.mu.Unlock()

	l.waiting[address] = channel

	return address, channel, func() {
		l.mu.Lock()
		defer l.mu.Unlock()

		delete(l.waiting, address)
	}
}

// Reply implements [Exchange].
func (l *local) Reply(_ context.Context, address string, body []byte) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	channel, ok := l.waiting[address]
	if ok {
		// The channel has room: the caller gets one reply.
		delete(l.waiting, address)

		channel <- body
	}

	return nil
}
