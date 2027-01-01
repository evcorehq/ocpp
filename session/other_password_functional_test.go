//go:build !unit && !integration

package session_test

import (
	"context"
	"testing"
	"time"

	"github.com/evcorehq/ocpp/session"
	"github.com/evcorehq/ocpp16/memstore"
	"github.com/evcorehq/ocppcore"
	"github.com/evcorehq/ocppcore/engine"
	"github.com/evcorehq/ocppcore/registry"
)

// brokenStations fails the next Update with err, if there is one.
type brokenStations struct {
	*registry.Memory

	err error
}

func (b *brokenStations) Update(
	ctx context.Context,
	identity string,
	change func(registry.Station) registry.Station,
) error {
	if b.err != nil {
		err := b.err
		b.err = nil

		return err
	}

	//nolint:wrapcheck // The test compares the error.
	return b.Memory.Update(ctx, identity, change)
}

// The work of a CALL also takes out a late password CALL of another caller, and
// the registry fails for the end of that password. The new CALL went out, so
// its caller waits for the answer and hears no error.
func TestWork_EndOfOtherPasswordFails(t *testing.T) {
	t.Parallel()

	stations := new(brokenStations)
	fix, posted, clock := brokenFixture(t, stations)
	fix.queued(t, posted, clearCall, keyCall)
	clock.move(answerTime + time.Second)
	fix.failsOnce(t, posted, stations, errBroken)

	posted.wantReplies(t, "caller-1 no_answer", "caller-2 "+notSent)
	fix.sent.want(t, clearCall, unlockCall)
}

// The same, and the new CALL waits for its turn. It goes out later.
func TestWork_EndOfOtherPasswordFailsWhileWaiting(t *testing.T) {
	t.Parallel()

	const second = `[2,"clear-2","ClearCache",{}]`

	for name, fault := range map[string]error{
		"database fault": errBroken, "conflict": ocppcore.ErrConflict,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			stations := new(brokenStations)
			fix, posted, clock := brokenFixture(t, stations)
			fix.queued(t, posted, clearCall, second, keyCall)
			clock.move(answerTime - pause)
			fix.frame(t, clearResult) // The second one goes out.
			clock.move(answerTime + time.Second)
			fix.failsOnce(t, posted, stations, fault)

			posted.wantReplies(t, "caller-1 frame", "caller-3 "+notSent)
			fix.frame(t, `[3,"clear-2",{"status":"Accepted"}]`)
			fix.sent.want(t, clearCall, second, unlockCall)
		})
	}
}

// The same in a program with one instance, where Call does the work itself.
func TestCall_EndOfOtherPasswordFails(t *testing.T) {
	t.Parallel()

	stations, clock := new(brokenStations), new(lateClock)
	config := noConfig()
	config.Now = clock.now
	fix := newFixture(t, engine.OCPP16, config)
	fix.useStations(stations)

	first := fix.callAsync(t.Context(), t, clearCall)
	fix.sent.want(t, clearCall)
	password := fix.callAsync(t.Context(), t, keyCall)
	fix.wantQueued(t)
	clock.move(answerTime + time.Second)

	stations.err = errBroken
	results := fix.callAsync(t.Context(), t, unlockCall)
	fix.sent.want(t, clearCall, unlockCall)
	fix.frame(t, unlockResult)
	wantAnswer(t, results, unlockResult)
	wantError(t, (<-first).err, session.ErrNoAnswer)
	wantError(t, (<-password).err, session.ErrNotSent)
}

// notSent is a part of the reply that says that a CALL did not go out.
const notSent = `"not_sent"`

// brokenFixture is lateFixture with a registry that can fail.
func brokenFixture(
	t *testing.T, stations *brokenStations,
) (fixture, postedWork, *lateClock) {
	t.Helper()

	fix, posted, clock := lateFixture(t)
	fix.useStations(stations)

	return fix, posted, clock
}

// useStations makes the engine use stations, with the station of the fixture.
func (fix fixture) useStations(stations *brokenStations) {
	stations.Memory = fix.stations

	//nolint:exhaustruct_v5 // The version of the test, no Decider.
	*fix.rules = *engine.New(engine.Config{
		Stations: stations, Store16: memstore.New(),
	})
}

// queued does the work of the calls.
func (fix fixture) queued(t *testing.T, posted postedWork, calls ...string) {
	t.Helper()

	for _, call := range calls {
		fix.callAsync(t.Context(), t, call)
		fix.work(t, <-posted.bodies)
	}
}

// failsOnce does the work of unlockCall with a registry that fails once. Work
// returns the fault, so the log has it, and the queue repeats the work.
func (fix fixture) failsOnce(
	t *testing.T, posted postedWork, stations *brokenStations, fault error,
) {
	t.Helper()

	fix.callAsync(t.Context(), t, unlockCall)

	body := <-posted.bodies
	stations.err = fault

	wantError(t, fix.runner.Work(t.Context(), station, body), fault)
	fix.work(t, body)
}
