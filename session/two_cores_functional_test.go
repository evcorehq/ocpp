//go:build !unit && !integration

package session_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/evcorehq/ocpp/session"
	"github.com/evcorehq/ocppcore"
	"github.com/evcorehq/ocppcore/engine"
)

// passwordCall is a CALL of OCPP 2.1 that changes the password.
const passwordCall = `[2,"key-21","SetVariables",{"setVariableData":[{` +
	`"attributeValue":"0123456789abcdefGHIJ",` +
	`"component":{"name":"SecurityCtrlr"},` +
	`"variable":{"name":"BasicAuthPassword"}}]}]`

// reopen returns fix with a newer connection of the station.
func (fix fixture) reopen(t *testing.T) fixture {
	t.Helper()

	fix.conn = connection(newerConn, engine.OCPP16)

	err := fix.runner.Open(t.Context(), fix.conn)
	if err != nil {
		t.Fatalf(openFailed, err)
	}

	return fix
}

// wantNone checks that no reply that came has part.
func (p postedWork) wantNone(t *testing.T, part string) {
	t.Helper()

	for range len(p.replies) {
		if body := <-p.replies; bytes.Contains(body, []byte(part)) {
			t.Errorf("reply %s, want no %s", body, part)
		}
	}
}

// "The same work twice has one effect" (Runner.Work). A core that lost its
// place in the queue does the work again after the station connected again. The
// station must not get the CALL a second time.
func TestWork_TwiceAcrossReconnect(t *testing.T) {
	t.Parallel()

	fix, posted, _ := lateFixture(t)
	fix.callAsync(t.Context(), t, unlockCall)

	body := <-posted.bodies
	fix.work(t, body)

	slow := fix
	slow.runner = fix.otherCore(posted)

	fix = fix.reopen(t)
	slow.work(t, body)
	fix.sent.want(t, unlockCall)
}

// The same with a CALL that changes the password. The station can have the
// password from the first connection, so the change stays open when the second
// connection closes.
func TestWork_PasswordAcrossReconnect(t *testing.T) {
	t.Parallel()

	fix, posted, _ := lateFixture(t)
	fix.callAsync(t.Context(), t, keyCall)

	body := <-posted.bodies
	fix.work(t, body)

	slow := fix
	slow.runner = fix.otherCore(posted)

	fix = fix.reopen(t)
	fix.callAsync(t.Context(), t, clearCall)
	fix.work(t, <-posted.bodies)
	slow.work(t, body)

	err := fix.runner.Closed(t.Context(), fix.conn)
	if err != nil {
		t.Fatalf("Closed: %v", err)
	}

	fix.wantChanges(t, oneChange)
}

// ErrNotSent and ErrOffline say that the CALL did not go out. A core that takes
// a CALL back, or ends its connection, loses the save to another core, which
// sends the CALL. The caller must not hear that it did not go out.
func TestRunner_NotSentOnlyWhenSaved(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		end   func(ctx context.Context, fix fixture) error
		wrong string
	}{
		"taken back": {
			end: func(ctx context.Context, fix fixture) error {
				return fix.runner.Work(ctx, station, []byte(
					`{"caller":"caller","cancel":"unlock-1"}`,
				))
			},
			wrong: `"not_sent"`,
		},
		"closed": {
			end: func(ctx context.Context, fix fixture) error {
				return fix.runner.Closed(ctx, fix.conn)
			},
			wrong: `"offline"`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fix, posted := sentByOther(t)
			wantError(t, test.end(t.Context(), fix), ocppcore.ErrConflict)
			fix.sent.want(t, clearCall, unlockCall)

			// The queue gives the work again.
			wantError(t, test.end(t.Context(), fix), nil)
			posted.wantNone(t, test.wrong)
		})
	}
}

// sentByOther returns a fixture with a CALL in its outbox, which another core
// sends just before the next save.
func sentByOther(t *testing.T) (fixture, postedWork) {
	t.Helper()

	fix, posted, _ := lateFixture(t)
	for _, call := range []string{clearCall, unlockCall} {
		fix.callAsync(t.Context(), t, call)
		fix.work(t, <-posted.bodies)
	}

	other := fix
	other.runner = fix.otherCore(posted)
	fix.store.before = func() { other.frame(t, clearResult) }

	return fix, posted
}

// A message that the core could not save comes again. Until it is saved, the
// CALLs that it drops can still go out, so their callers hear nothing.
func TestFrame_DroppedOnlyWhenSaved(t *testing.T) {
	t.Parallel()

	var dropped engine.DroppedCall

	dropped.Call.Caller = "caller"
	dropped.Err = errBroken

	_, posted, _ := lateFixture(t)
	config := noConfig()
	config.Exchange = posted
	config.Receive = func(
		ctx context.Context,
		_ session.Connection,
		_ engine.Message,
		handle func(context.Context) (engine.Step, error),
	) (engine.Step, error) {
		step, err := handle(ctx)
		step.Dropped = []engine.DroppedCall{dropped}

		return step, err
	}

	fix := newFixture(t, engine.OCPP16, config)
	fix.store.allow(noSaves)
	wantError(t, fix.take(t, heartbeat), errBroken)
	posted.wantReplies(t)

	fix.store.allow(allSaves)
	fix.frame(t, heartbeat)
	posted.wantReplies(t, "fault")
}

// keptAnswer returns a fixture of OCPP 2.1 with an answer in its outbox that
// did not reach the station, and the work of passwordCall. The calls went
// out before.
func keptAnswer(
	t *testing.T, calls ...string,
) (fixture, postedWork, []byte) {
	t.Helper()

	_, posted, _ := lateFixture(t)
	config := noConfig()
	config.Exchange = posted
	fix := newFixture(t, engine.OCPP21, config)
	fix.frame(t, bootCall)

	for _, call := range calls {
		fix.callAsync(t.Context(), t, call)
		fix.work(t, <-posted.bodies)
	}

	fix.sent.fail(errBroken)
	wantError(t, fix.take(t, bootCall), errBroken)
	fix.sent.fail(nil)

	fix.callAsync(t.Context(), t, passwordCall)

	return fix, posted, <-posted.bodies
}

// The core saves a CALL behind another one and writes an old answer. Then it
// loses the save without that answer to another core. The CALL is saved, so it
// must go out when its turn comes.
func TestWork_KeptWhenAnswerSaveConflicts(t *testing.T) {
	t.Parallel()

	fix, posted, body := keptAnswer(t, clearCall)
	fix.store.before = func() {
		fix.store.before = func() { conflict(t, fix) }
	}

	fix.work(t, body)
	fix.wantChanges(t, oneChange)
	posted.wantReplies(t)

	fix.frame(t, clearResult)

	if sent := fix.sent.all(); sent[len(sent)-oneFrame] != passwordCall {
		t.Errorf("sent %q, want the CALL at the end", sent)
	}
}

// The same with a fault of the store, and the CALL goes on the wire at once.
// Its caller must wait for the answer, and hear of no fault.
func TestWork_KeptWhenAnswerSaveFails(t *testing.T) {
	t.Parallel()

	const oneSave = 1

	fix, posted, body := keptAnswer(t)
	fix.store.allow(oneSave)
	fix.work(t, body)
	fix.store.allow(allSaves)

	fix.wantChanges(t, oneChange)
	posted.wantReplies(t)
}
