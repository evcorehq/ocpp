package session

import (
	"fmt"
	"sync"

	"github.com/evcorehq/ocppcore/engine"
)

// oneAnswer is the number of answers that a caller waits for.
const oneAnswer = 1

// answer is what a waiting [Runner.Call] gets: the CALLRESULT or CALLERROR, or
// the error that ended the wait.
type answer struct {
	message engine.Message
	err     error
}

// waitKey names one CALL of the CSMS that a caller waits for.
type waitKey struct {
	// station is the key of the station identity.
	station   string
	messageID string
}

// waiters holds the callers of [Runner.Call] that wait for an answer. The zero
// value has none.
type waiters struct {
	waiting map[waitKey]chan answer
	mu      sync.Mutex
}

// add returns the channel that gets the answer to wait.
func (w *waiters) add(wait waitKey) <-chan answer {
	answers := make(chan answer, oneAnswer)

	w.mu.Lock()
	defer w.mu.Unlock()

	if w.waiting == nil {
		w.waiting = make(map[waitKey]chan answer)
	}

	w.waiting[wait] = answers

	return answers
}

func (w *waiters) remove(wait waitKey) {
	w.mu.Lock()
	defer w.mu.Unlock()

	delete(w.waiting, wait)
}

// deliver hands got to the caller that waits for wait, if any.
func (w *waiters) deliver(wait waitKey, got answer) {
	w.mu.Lock()
	defer w.mu.Unlock()

	answers, ok := w.waiting[wait]
	if ok {
		delete(w.waiting, wait)

		// The channel has room: deliver removes the caller, so it gets one
		// answer.
		answers <- got
	}
}

// fail tells every caller that waits for the station that it went offline.
func (w *waiters) fail(stationID string) {
	var noMessage engine.Message

	w.mu.Lock()
	defer w.mu.Unlock()

	for wait, answers := range w.waiting {
		if wait.station == key(stationID) {
			delete(w.waiting, wait)

			answers <- answer{message: noMessage, err: fmt.Errorf(
				wrapStation, stationID, ErrOffline,
			)}
		}
	}
}
