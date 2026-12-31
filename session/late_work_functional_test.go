//go:build !unit && !integration

package session_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/evcorehq/ocppcore"
	"github.com/evcorehq/ocppcore/engine"
)

// postedWork is an Exchange that keeps the work of the test, as a queue does.
type postedWork chan []byte

func (p postedWork) Post(_ context.Context, _ string, body []byte) error {
	p <- body

	return nil
}

func (postedWork) Expect() (string, <-chan []byte, func()) {
	return "caller", make(chan []byte), func() {}
}

func (postedWork) Reply(context.Context, string, []byte) error { return nil }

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

			body := <-posted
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

	posted := make(postedWork, enough)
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
