//go:build !unit && !integration

package session_test

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/evcorehq/ocpp/session"
	"github.com/evcorehq/ocppcore"
	"github.com/evcorehq/ocppcore/engine"
	"github.com/evcorehq/ocppcore/registry"
	"github.com/evcorehq/ocppsecurity"
)

const (
	keyCall = `[2,"key-1","ChangeConfiguration",` +
		`{"key":"AuthorizationKey",` +
		`"value":"46454443424139383736353433323130"}]`
	keyResult = `[3,"key-1",{"status":"Accepted"}]`
	noChanges = 0
	oneChange = 1
)

// wantChanges checks the number of passwords that the station may still accept.
func (fix fixture) wantChanges(t *testing.T, want int) {
	t.Helper()

	found, err := fix.stations.Station(t.Context(), station)
	if err != nil {
		t.Fatalf("Station: %v", err)
	}

	if len(found.KeyChanges) != want {
		t.Errorf("%d open changes, want %d", len(found.KeyChanges), want)
	}
}

// A station that never got a new password cannot connect with it: only the
// CALL that went out opens a change (OCPP 1.6 Security Whitepaper, A01).
func TestCall_PasswordNeverSent(t *testing.T) {
	t.Parallel()

	for name, end := range map[string]struct {
		change func(t *testing.T, fix fixture, stop context.CancelFunc)
		want   error
	}{
		"closed": {func(t *testing.T, fix fixture, _ context.CancelFunc) {
			t.Helper()

			err := fix.runner.Closed(t.Context(), fix.conn)
			if err != nil {
				t.Errorf(closedFailed, err)
			}
		}, session.ErrOffline},
		"replaced": {func(t *testing.T, fix fixture, _ context.CancelFunc) {
			t.Helper()

			err := fix.runner.Open(
				t.Context(), connection("conn-2", engine.OCPP16),
			)
			if err != nil {
				t.Errorf(openFailed, err)
			}
		}, session.ErrOffline},
		"taken back": {func(_ *testing.T, _ fixture, stop context.CancelFunc) {
			stop()
		}, context.Canceled},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fix := newFixture16(t)
			first := fix.callAsync(t.Context(), t, clearCall)
			fix.sent.want(t, clearCall)

			ctx, stop := context.WithCancel(t.Context())
			defer stop()

			queued := fix.callAsync(ctx, t, keyCall)
			fix.wantQueued(t)
			fix.wantChanges(t, oneChange)

			end.change(t, fix, stop)
			wantError(t, (<-queued).err, end.want)
			fix.wantChanges(t, noChanges)
			fix.sent.want(t, clearCall)

			// The first caller waits until the connection closes.
			err := fix.runner.Closed(t.Context(), fix.conn)
			if err != nil {
				t.Errorf(closedFailed, err)
			}

			<-first
		})
	}
}

// The engine opens the change before it saves the session. When the save fails,
// the CALL never goes out.
func TestCall_PasswordNotSaved(t *testing.T) {
	t.Parallel()

	fix := newFixture16(t)
	fix.store.allow(noSaves)
	wantBroken(t, fix.call(t, keyCall))
	fix.wantChanges(t, noChanges)
	fix.sent.want(t)
}

// The station may have the password of a CALL that went out, also when it did
// not answer.
func TestCall_PasswordSent(t *testing.T) {
	t.Parallel()

	fix := newFixture16(t)
	sent := fix.callAsync(t.Context(), t, keyCall)
	fix.sent.want(t, keyCall)

	err := fix.runner.Closed(t.Context(), fix.conn)
	if err != nil {
		t.Fatalf(closedFailed, err)
	}

	wantError(t, (<-sent).err, session.ErrNoAnswer)
	fix.wantChanges(t, oneChange)
}

// The station may also have the password of a CALL that another core expired,
// or whose connection it replaced, while the first core still sent it.
func TestCall_PasswordSentLate(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(fixture, *testing.T){
		"expired": fixture.expire, "replaced": fixture.replace,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fix := newFixture16(t)
			fix.sent.after = func() error {
				change(fix, t)

				return errBroken
			}

			wantBroken(t, fix.call(t, keyCall))
			fix.wantChanges(t, oneChange)
			fix.sent.want(t, keyCall)
		})
	}
}

// expire ends the CALL in flight, as another core does after its timeout.
func (fix fixture) expire(t *testing.T) {
	t.Helper()

	current, err := fix.store.Load(t.Context(), station)
	if err != nil {
		t.Errorf("Load: %v", err)
	}

	current, _ = current.Expire(time.Now().Add(time.Hour))

	_, err = fix.store.Save(t.Context(), current)
	if err != nil {
		t.Errorf("Save: %v", err)
	}
}

// replace opens a new connection of the station on another core.
func (fix fixture) replace(t *testing.T) {
	t.Helper()

	err := fix.otherCore(nil).Open(
		t.Context(), connection("conn-2", engine.OCPP16),
	)
	if err != nil {
		t.Errorf(openFailed, err)
	}
}

// Two cores can take the same CALL, when the first one lost its place in the
// queue. The one that saves it later leaves the change to the other, also when
// the station has a new connection since.
func TestCall_PasswordSavedByOther(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		change func(fixture, *testing.T)
		want   error
	}{
		"taken":          {fixture.takenByOther, nil},
		"new connection": {fixture.replace, ocppcore.ErrConflict},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fix, posted, _ := lateFixture(t)
			fix.callAsync(t.Context(), t, keyCall)

			fix.store.before = func() { test.change(fix, t) }

			err := fix.runner.Work(t.Context(), station, <-posted.bodies)
			wantError(t, err, test.want)
			fix.wantChanges(t, oneChange)
			fix.sent.want(t)
		})
	}
}

// takenByOther saves that the CALL keyCall was taken, as another core does.
func (fix fixture) takenByOther(t *testing.T) {
	t.Helper()

	current, err := fix.store.Load(t.Context(), station)
	if err != nil {
		t.Errorf("Load: %v", err)
	}

	_, err = fix.store.Save(t.Context(), current, ocppcore.MessageKey{
		Identity: current.Identity, ConnectionId: current.ConnectionId,
		Sender: ocppcore.CSMSToStation, MessageId: "key-1",
	})
	if err != nil {
		t.Errorf("Save: %v", err)
	}
}

// otherCore returns the Runner of another core with the same stores.
func (fix fixture) otherCore(exchange session.Exchange) *session.Runner {
	return fix.coreWith(exchange, fix.store)
}

// coreWith is otherCore with a store in front of the shared one.
func (fix fixture) coreWith(
	exchange session.Exchange, store ocppcore.SessionStore,
) *session.Runner {
	config := noConfig()
	config.Exchange = exchange
	config.Engine = func() *engine.Engine { return fix.rules }
	config.Store, config.Sender = store, fix.sent

	return session.New(config)
}

// Two cores take the same CALL, and the first one puts it in the outbox, behind
// a CALL that waits for its answer. The second one cannot save the session. It
// must leave the CALL and its change to the first: the caller gets the answer
// from there.
func TestWork_QueuedByOther(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(fix fixture){
		"taken": func(fixture) {},
		"fault": func(fix fixture) { fix.store.allow(noSaves) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fix, posted, _ := lateFixture(t)
			fix.callAsync(t.Context(), t, clearCall)
			fix.work(t, <-posted.bodies)
			fix.sent.want(t, clearCall)

			fix.callAsync(t.Context(), t, keyCall)

			body := <-posted.bodies
			other := fix
			other.runner = fix.otherCore(posted)
			fix.store.before = func() {
				other.work(t, body)
				change(fix)
			}

			fix.work(t, body)
			fix.store.allow(allSaves)
			fix.wantQueued(t)
			fix.wantChanges(t, oneChange)
			posted.wantReplies(t)

			fix.frame(t, clearResult)
			fix.sent.want(t, clearCall, keyCall)
			fix.frame(t, keyResult)
			posted.wantReplies(t, "frame", "frame")
			fix.wantChanges(t, noChanges)
		})
	}
}

// work lets the core do the work of the queue.
func (fix fixture) work(t *testing.T, body []byte) {
	t.Helper()

	err := fix.runner.Work(t.Context(), station, body)
	if err != nil {
		t.Fatalf("Work: %v", err)
	}
}

// The station can have stored each password that it did not answer (A01.FR.03),
// so the CSMS sends no more of them. The caller is told so.
func TestCall_TooManyPasswords(t *testing.T) {
	t.Parallel()

	const limit = 4

	fix := newFixture16(t)

	hash, err := ocppsecurity.HashBasicAuthPassword("0123456789abcdef")
	if err != nil {
		t.Fatalf("HashBasicAuthPassword: %v", err)
	}

	for index := range limit {
		err := fix.stations.Update(t.Context(), station,
			func(known registry.Station) registry.Station {
				return known.ProposeKey(registry.Call{
					MessageID: strconv.Itoa(index),
					Action:    "ChangeConfiguration",
				}, "", hash)
			},
		)
		if err != nil {
			t.Fatalf("Update: %v", err)
		}
	}

	wantError(t, fix.call(t, keyCall), engine.ErrTooManyPasswords)
	fix.sent.want(t)
	fix.wantChanges(t, limit)
}
