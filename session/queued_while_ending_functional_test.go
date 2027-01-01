//go:build !unit && !integration

package session_test

import (
	"bytes"
	"context"
	"testing"
)

// watchedDelete runs before ahead of the first Delete.
type watchedDelete struct {
	*faultyStore

	before func()
}

func (w *watchedDelete) Delete(
	ctx context.Context, identity, connectionID string,
) error {
	if before := w.before; before != nil {
		w.before = nil
		before()
	}

	//nolint:wrapcheck // The test compares the error.
	return w.faultyStore.Delete(ctx, identity, connectionID)
}

// One core ends the connections of a gateway that stopped, outside the order of
// the queue. Just before it deletes the session, another core puts a CALL with
// a new password in the outbox. The CALL never goes out, so its caller hears
// that, and its password ends.
func TestClosed_CallQueuedMeanwhile(t *testing.T) {
	t.Parallel()

	fix, posted, _ := lateFixture(t)
	fix.callAsync(t.Context(), t, clearCall)
	fix.work(t, <-posted.bodies)
	fix.callAsync(t.Context(), t, keyCall)

	body := <-posted.bodies
	store := &watchedDelete{faultyStore: fix.store, before: nil}
	ending := fix.coreWith(posted, store)
	store.before = func() { fix.work(t, body) }

	// The core repeats an end that fails.
	if ending.Closed(t.Context(), fix.conn) != nil {
		err := ending.Closed(t.Context(), fix.conn)
		if err != nil {
			t.Fatalf("Closed: %v", err)
		}
	}

	fix.sent.want(t, clearCall)
	fix.wantChanges(t, noChanges)

	var offline bool
	for range len(posted.replies) {
		offline = offline || containsOffline(<-posted.replies)
	}

	if !offline {
		t.Error("the caller of the CALL in the outbox got no ErrOffline")
	}
}

func containsOffline(body []byte) bool {
	return bytes.Contains(body, []byte(`"offline"`))
}
