//go:build !unit && !integration

package session_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/evcorehq/ocpp/session"
	"github.com/evcorehq/ocppcore/engine"
)

// pause is the time between two commands of the CSMS in the tests of the
// timers. It is shorter than the time for an answer.
const pause = 10 * time.Second

// answerTime is the default time for an answer.
const answerTime = 30 * time.Second

// half divides a time in two.
const half = 2

// errQueueAway is the fault of a queue that is away.
var errQueueAway = errors.New("the queue is away")

// countedWakes does the work at once, as one core does, and counts the work
// that only wakes a session. Without a runner, it loses that work, as a core
// that stopped. The queue is away between from and until.
type countedWakes struct {
	*replies

	from, until   time.Time
	runner, waker *session.Runner
	wakes         int
	counting      sync.Mutex
}

func newCountedWakes() *countedWakes {
	counted := new(countedWakes)
	counted.replies = newReplies()

	return counted
}

func (c *countedWakes) Post(
	ctx context.Context, stationID string, body []byte,
) error {
	now := time.Now()
	if now.After(c.from) && now.Before(c.until) {
		return errQueueAway
	}

	if bytes.Contains(body, []byte(`"frame"`)) ||
		bytes.Contains(body, []byte(`"cancel"`)) {
		//nolint:wrapcheck // The test compares the error.
		return c.runner.Work(ctx, stationID, body)
	}

	c.counting.Lock()
	c.wakes++
	c.counting.Unlock()

	if c.waker == nil {
		return nil
	}

	//nolint:wrapcheck // The test compares the error.
	return c.waker.Work(ctx, stationID, body)
}

func (c *countedWakes) count() int {
	c.counting.Lock()
	defer c.counting.Unlock()

	return c.wakes
}

// A station answers no CALL, and the CSMS sends it one each 10 seconds. One
// CALL is in flight, so one timer is enough: one wake each 30 seconds. More
// timers grow without an end.
func TestCall_OneTimerForEachStation(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		const calls, most = 60, 21

		counted := newCountedWakes()
		config := noConfig()
		config.Exchange = counted
		fix := newFixture(t, engine.OCPP16, config)
		counted.runner, counted.waker = fix.runner, fix.runner

		for index := range calls {
			fix.callAsync(t.Context(), t, fmt.Sprintf(
				`[2,"clear-%d","ClearCache",{}]`, index,
			))
			time.Sleep(pause)
		}

		if got := counted.count(); got > most {
			t.Errorf("%d wakes in 10 minutes, want %d at most", got, most)
		}

		time.Sleep(time.Hour)
		synctest.Wait()

		got := counted.count()

		time.Sleep(time.Hour)

		if later := counted.count(); later != got {
			t.Errorf("%d wakes without a CALL", later-got)
		}
	})
}

// The queue is away when the timer ends. The CALL that waits goes out once the
// queue is back, without a message of the station or a new command.
func TestCall_TimerDuringFault(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		counted := newCountedWakes()
		config := noConfig()
		config.Exchange = counted
		fix := newFixture(t, engine.OCPP16, config)
		counted.runner, counted.waker = fix.runner, fix.runner
		counted.from = time.Now().Add(pause)
		counted.until = counted.from.Add(answerTime - pause/half)

		fix.callAsync(t.Context(), t, clearCall)
		time.Sleep(pause)
		fix.callAsync(t.Context(), t, unlockCall)
		synctest.Wait()

		time.Sleep(answerTime - pause/half - time.Second)
		synctest.Wait()
		fix.sent.want(t, clearCall)

		time.Sleep(pause / half)
		synctest.Wait()
		fix.sent.want(t, clearCall, unlockCall)
		time.Sleep(time.Hour)
	})
}

// The core that started the timer stops. Another core gets a message of the
// station meanwhile, so it starts its own, and the CALL that waits goes out.
func TestCall_TimerOfAnotherCore(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		stopped, working := newCountedWakes(), newCountedWakes()
		working.replies = stopped.replies // The queue is the same.
		config := noConfig()
		config.Exchange = stopped
		fix := newFixture(t, engine.OCPP16, config)
		stopped.runner = fix.runner
		stopped.from = time.Now().Add(pause)
		stopped.until = stopped.from.Add(answerTime * half)

		fix.callAsync(t.Context(), t, clearCall)
		time.Sleep(pause)
		fix.callAsync(t.Context(), t, unlockCall)
		synctest.Wait()
		fix.sent.want(t, clearCall)

		other := fix
		other.runner = fix.otherCore(working)
		working.runner, working.waker = other.runner, other.runner
		other.frame(t, `[2,"beat-1","Heartbeat",{}]`)

		time.Sleep(answerTime - pause + time.Second)
		synctest.Wait()
		fix.sent.want(t, clearCall, `[3,"beat-1"`, unlockCall)
		time.Sleep(time.Hour)
	})
}
