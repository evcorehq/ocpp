//go:build !unit && !integration

package main

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/evcorehq/ocpp/link"
	"github.com/evcorehq/ocppqueue/memory"
)

// watchedNodes tells when the core reads the heartbeats. Each read fails with
// the next error of faults.
type watchedNodes struct {
	*link.MemoryNodes

	reads  chan time.Time
	faults chan error
}

func (n watchedNodes) Nodes(context.Context) ([]link.Node, error) {
	n.reads <- time.Now()

	return nil, <-n.faults
}

// The core waits for a new heartbeat of each node after its start, and after a
// fault of the queue or of the database: the old ones say nothing then.
func TestCore_WatchNodes(t *testing.T) {
	t.Parallel()
	synctest.Test(t, testWatchNodes)
}

func testWatchNodes(t *testing.T) {
	t.Helper()

	nodes := watchedNodes{
		MemoryNodes: nil, reads: make(chan time.Time), faults: make(chan error),
	}
	config := memoryConfig(memory.NewBroker().Open())
	config.Nodes = nodes
	composed := newCore(config)

	ctx, stop := context.WithCancel(t.Context())
	defer stop()

	start := time.Now()

	go composed.watchNodes(ctx)

	wantRead := func(after time.Duration, fault error) {
		t.Helper()

		read := <-nodes.reads
		if took := read.Sub(start); took != after {
			t.Errorf("read after %v, want %v", took, after)
		}

		start = read

		nodes.faults <- fault
	}

	wantRead(link.NodeTimeout, nil)

	// The database is away for two reads. The 30 seconds count from the read
	// that works, which ends no connection.
	wantRead(nodeCheckInterval, context.DeadlineExceeded)
	wantRead(nodeCheckInterval, context.DeadlineExceeded)
	wantRead(nodeCheckInterval, nil)
	wantRead(link.NodeTimeout, nil)

	// The next check finds the fault of the queue, and waits again.
	composed.queueFaults.Add(oneFault)
	wantRead(nodeCheckInterval+link.NodeTimeout, nil)
	wantRead(nodeCheckInterval, nil)
}
