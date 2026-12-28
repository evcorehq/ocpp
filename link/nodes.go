package link

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// wrapNodes wraps the error of ctx.
const wrapNodes = "nodes: %w"

// Node is a gateway node, as its last heartbeat shows it.
type Node struct {
	// ID is the gateway node id, as in [Conn.GatewayID].
	ID string
	// BootID names the run of the node, as in [Conn.BootID].
	BootID string
	// Age is the time since the last heartbeat.
	Age time.Duration
}

// Nodes keeps the last heartbeat of each gateway node, for all operators. An
// implementation is safe for concurrent use.
type Nodes interface {
	// Beat stores a heartbeat of the node, in place of the one before.
	Beat(ctx context.Context, gatewayID, bootID string) error
	// Nodes returns every node that has sent a heartbeat.
	Nodes(ctx context.Context) ([]Node, error)
	// Forget removes the node when its last heartbeat is as old as in node or
	// older, so a node that came back stays.
	Forget(ctx context.Context, node Node) error
}

// MemoryNodes is a [Nodes] store in memory, for tests and for projects that
// embed the engine. The zero value is empty and ready to use.
type MemoryNodes struct {
	beats map[string]beat
	mu    sync.Mutex
}

var _ Nodes = (*MemoryNodes)(nil)

// beat is the last heartbeat of a node.
type beat struct {
	receivedAt time.Time
	bootID     string
}

// Beat implements [Nodes].
func (m *MemoryNodes) Beat(
	ctx context.Context,
	gatewayID, bootID string,
) error {
	err := ctx.Err()
	if err != nil {
		return fmt.Errorf(wrapNodes, err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.beats == nil {
		m.beats = make(map[string]beat)
	}

	m.beats[gatewayID] = beat{receivedAt: time.Now(), bootID: bootID}

	return nil
}

// Nodes implements [Nodes].
func (m *MemoryNodes) Nodes(ctx context.Context) ([]Node, error) {
	err := ctx.Err()
	if err != nil {
		return nil, fmt.Errorf(wrapNodes, err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	var nodes []Node

	for gatewayID, last := range m.beats {
		nodes = append(nodes, Node{
			ID: gatewayID, BootID: last.bootID,
			Age: time.Since(last.receivedAt),
		})
	}

	return nodes, nil
}

// Forget implements [Nodes].
func (m *MemoryNodes) Forget(ctx context.Context, node Node) error {
	err := ctx.Err()
	if err != nil {
		return fmt.Errorf(wrapNodes, err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	last, ok := m.beats[node.ID]
	if ok && time.Since(last.receivedAt) >= node.Age {
		delete(m.beats, node.ID)
	}

	return nil
}
