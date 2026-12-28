package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/evcorehq/ocpp/link"
	"github.com/evcorehq/ocpp/postgres/gen"
)

// Nodes is the [link.Nodes] store on the table gateway_node. The gateway nodes
// serve every operator. Build it with [NewNodes]. It is safe for concurrent
// use.
type Nodes struct {
	queries *gen.Queries
}

var _ link.Nodes = (*Nodes)(nil)

// NewNodes returns the store of the gateway nodes on database.
func NewNodes(database *sql.DB) *Nodes {
	return &Nodes{queries: gen.New(database)}
}

// Beat implements [link.Nodes].
func (n *Nodes) Beat(ctx context.Context, gatewayID, bootID string) error {
	err := n.queries.PutNode(ctx, gen.PutNodeParams{
		GatewayID: gatewayID, BootID: bootID,
	})
	if err != nil {
		return fmt.Errorf("postgres: put node: %w", err)
	}

	return nil
}

// Nodes implements [link.Nodes].
func (n *Nodes) Nodes(ctx context.Context) ([]link.Node, error) {
	rows, err := n.queries.ListNodes(ctx)
	if err != nil {
		return nil, fmt.Errorf("postgres: list nodes: %w", err)
	}

	nodes := make([]link.Node, len(rows))
	for index, row := range rows {
		nodes[index] = link.Node{
			ID: row.GatewayID, BootID: row.BootID,
			Age: time.Duration(row.AgeMs) * time.Millisecond,
		}
	}

	return nodes, nil
}

// Forget implements [link.Nodes].
func (n *Nodes) Forget(ctx context.Context, node link.Node) error {
	err := n.queries.DeleteNode(ctx, gen.DeleteNodeParams{
		GatewayID: node.ID, AgeMs: node.Age.Milliseconds(),
	})
	if err != nil {
		return fmt.Errorf("postgres: delete node: %w", err)
	}

	return nil
}
