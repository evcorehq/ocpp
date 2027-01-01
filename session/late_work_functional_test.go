//go:build !unit && !integration

package session_test

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/evcorehq/ocppcore"
	"github.com/evcorehq/ocppcore/engine"
)

// nextCaller is the step between the numbers of two callers.
const nextCaller = 1

// postedWork is an Exchange that keeps the work of the test, as a queue does,
// and the replies to the callers. Each reply starts with its caller: caller-1
// for the first CALL.
type postedWork struct {
	bodies, replies chan []byte
	callers         *atomic.Int64
}

func (p postedWork) Post(_ context.Context, _ string, body []byte) error {
	p.bodies <- body

	return nil
}

func (p postedWork) Expect() (string, <-chan []byte, func()) {
	caller := fmt.Sprintf("caller-%d", p.callers.Add(nextCaller))

	return caller, make(chan []byte), func() {}
}

func (p postedWork) Reply(
	_ context.Context, caller string, body []byte,
) error {
	p.replies <- append([]byte(caller+" "), body...)

	return nil
}

// wantReplies checks each reply that came. A part is the caller and a piece of
// the reply, with a space between them, or only the piece.
func (p postedWork) wantReplies(t *testing.T, parts ...string) {
	t.Helper()

	if len(p.replies) != len(parts) {
		t.Fatalf("%d replies, want %d", len(p.replies), len(parts))
	}

	for _, part := range parts {
		body := <-p.replies

		for piece := range strings.FieldsSeq(part) {
			if !bytes.Contains(body, []byte(piece)) {
				t.Errorf("reply %s, want %q in it", body, piece)
			}
		}
	}
}

// lateClock is a clock that a test can move.
type lateClock struct {
	late time.Duration
	mu   sync.Mutex
}

func (c *lateClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	return time.Now().Add(c.late)
}

func (c *lateClock) move(late time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.late = late
}

// The save meets a conflict, for example with a frame of the station on another
// core, so the queue brings the work again. When the caller has given up by
// then, the CALL never goes out, and its password must not stay valid.
//
// A core can have sent the CALL on an older connection. Then the password
// stays, or the station would be locked out.
func TestWork_PasswordOfLateWork(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		change func(t *testing.T, fix fixture, clock *lateClock)
		sent   []string
		left   int
	}{
		"in time": {
			change: func(*testing.T, fixture, *lateClock) {},
			sent:   []string{keyCall}, left: oneChange,
		},
		"late": {
			change: func(_ *testing.T, _ fixture, clock *lateClock) {
				clock.move(time.Hour)
			},
			sent: nil, left: noChanges,
		},
		"late, on a new connection": {
			change: func(t *testing.T, fix fixture, clock *lateClock) {
				t.Helper()
				clock.move(time.Hour)

				err := fix.runner.Open(
					t.Context(), connection("conn-2", engine.OCPP16),
				)
				if err != nil {
					t.Errorf(openFailed, err)
				}
			},
			sent: nil, left: oneChange,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fix, posted, clock := lateFixture(t)
			fix.callAsync(t.Context(), t, keyCall)

			body := <-posted.bodies
			fix.store.before = func() { conflict(t, fix) }

			err := fix.runner.Work(t.Context(), station, body)
			wantError(t, err, ocppcore.ErrConflict)
			fix.wantChanges(t, oneChange)

			test.change(t, fix, clock)

			err = fix.runner.Work(t.Context(), station, body)
			if err != nil {
				t.Fatalf("Work: %v", err)
			}

			fix.sent.want(t, test.sent...)
			fix.wantChanges(t, test.left)
		})
	}
}

// lateFixture returns a fixture whose work waits in the channel, and its clock.
func lateFixture(t *testing.T) (fixture, postedWork, *lateClock) {
	t.Helper()

	const enough = 4

	posted := postedWork{
		bodies:  make(chan []byte, enough),
		replies: make(chan []byte, enough),
		callers: new(atomic.Int64),
	}
	clock := new(lateClock)
	config := noConfig()
	config.Exchange = posted
	config.Now = clock.now

	return newFixture(t, engine.OCPP16, config), posted, clock
}

// conflict saves the session, as another core does.
func conflict(t *testing.T, fix fixture) {
	t.Helper()

	current, err := fix.store.Load(t.Context(), station)
	if err != nil {
		t.Errorf("Load: %v", err)
	}

	_, err = fix.store.Save(t.Context(), current)
	if err != nil {
		t.Errorf("Save: %v", err)
	}
}

// One core is about to save the CALL when another one refuses it, because it is
// late. The first one must not send it any more: its password is no longer
// valid.
func TestWork_LateOnOneCore(t *testing.T) {
	t.Parallel()

	fix, posted, clock := lateFixture(t)
	fix.callAsync(t.Context(), t, keyCall)

	body := <-posted.bodies
	other := fix
	other.runner = fix.otherCore(posted)
	fix.store.before = func() {
		clock.move(time.Hour)
		fix.work(t, body)
	}

	other.work(t, body)

	fix.sent.want(t)
	fix.wantChanges(t, noChanges)
	posted.wantReplies(t, "fault")
}

// The core with the callers stopped, so nobody takes back the CALLs that wait
// in the outbox. After their deadline the station must not get them any more,
// and a password in one of them ends. A caller that does wait hears it.
func TestFrame_LateCallsInOutbox(t *testing.T) {
	t.Parallel()

	fix, posted, clock := lateFixture(t)
	for _, call := range []string{clearCall, unlockCall, keyCall} {
		fix.callAsync(t.Context(), t, call)
		fix.work(t, <-posted.bodies)
	}

	fix.sent.want(t, clearCall)
	fix.wantChanges(t, oneChange)
	clock.move(time.Minute)
	fix.frame(t, heartbeat)

	fix.sent.want(t, clearCall, answered)
	fix.wantChanges(t, noChanges)
	posted.wantReplies(t,
		"caller-1 no_answer", "caller-2 "+notSent, "caller-3 "+notSent)
}
