package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/evcorehq/ocpp/link"
	"github.com/evcorehq/ocpp/postgres/gen"
	"github.com/evcorehq/ocppsecurity"
)

// noRows is the count of rows of a statement that changed nothing.
const noRows = 0

// empty is the length of a list without elements.
const empty = 0

// pageSize returns the limit of a list as PostgreSQL takes it.
func pageSize(limit int) int32 {
	return int32(min(limit, math.MaxInt32)) //nolint:gosec // min limits it.
}

// Connections is the [link.Routes] store on the table station_connection.
// Build it with [NewConnections]. It is safe for concurrent use.
type Connections struct {
	scope
}

var _ link.Routes = (*Connections)(nil)

// NewConnections returns the store of the station connections on database
// for the operator with the id.
func NewConnections(database *sql.DB, operatorID string) *Connections {
	return &Connections{
		scope{database: database, operatorID: operatorID},
	}
}

// Link implements [link.Routes].
func (c *Connections) Link(
	ctx context.Context,
	stationID string,
) (link.Link, error) {
	if strings.Contains(stationID, nul) {
		return link.Link{}, fmt.Errorf(wrapStation, stationID, link.ErrOffline)
	}

	row, err := c.queries().GetConnection(ctx, gen.GetConnectionParams{
		OperatorID: c.operatorID,
		Identity:   stationID,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return link.Link{}, fmt.Errorf(wrapStation, stationID, link.ErrOffline)
	}

	if err != nil {
		return link.Link{}, fmt.Errorf("postgres: get connection: %w", err)
	}

	return link.Link{
		Conn: link.Conn{
			StationID:      row.Identity,
			ConnectionID:   row.ConnectionID,
			GatewayID:      row.GatewayID,
			BootID:         row.BootID,
			Subprotocol:    row.Subprotocol,
			PendingProfile: ocppsecurity.Profile(row.PendingProfile),
		},
		Open:   row.Open,
		Ending: row.Ending,
	}, nil
}

// Node implements [link.Routes].
func (c *Connections) Node(
	ctx context.Context,
	gatewayID string,
) ([]link.Conn, error) {
	rows, err := c.queries().ListOpenConnections(
		ctx, gen.ListOpenConnectionsParams{
			OperatorID: c.operatorID,
			GatewayID:  gatewayID,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("postgres: list connections: %w", err)
	}

	conns := make([]link.Conn, len(rows))
	for index, row := range rows {
		conns[index] = link.Conn{
			StationID:      row.Identity,
			ConnectionID:   row.ConnectionID,
			GatewayID:      row.GatewayID,
			BootID:         row.BootID,
			Subprotocol:    row.Subprotocol,
			PendingProfile: ocppsecurity.Profile(row.PendingProfile),
		}
	}

	return conns, nil
}

// Connected implements [link.Routes].
func (c *Connections) Connected(
	ctx context.Context,
	stationIDs []string,
) (map[string]bool, error) {
	list, err := json.Marshal(stationIDs)
	if err != nil {
		return nil, fmt.Errorf("postgres: station ids: %w", err)
	}

	open, err := c.queries().ListConnected(ctx, gen.ListConnectedParams{
		OperatorID: c.operatorID,
		Identities: list,
	})
	if err != nil {
		return nil, fmt.Errorf("postgres: list connected: %w", err)
	}

	connected := make(map[string]bool, len(open))
	for _, stationID := range open {
		connected[stationID] = true
	}

	return connected, nil
}

// Open implements [link.Routes].
func (c *Connections) Open(ctx context.Context, conn link.Conn) error {
	//nolint:gosec // a valid profile is 0 to 3
	pending := int32(conn.PendingProfile)

	err := c.queries().OpenConnection(ctx, gen.OpenConnectionParams{
		OperatorID:     c.operatorID,
		Identity:       conn.StationID,
		ConnectionID:   conn.ConnectionID,
		GatewayID:      conn.GatewayID,
		BootID:         conn.BootID,
		Subprotocol:    conn.Subprotocol,
		PendingProfile: pending,
	})
	if err != nil {
		return fmt.Errorf("postgres: open connection: %w", err)
	}

	return nil
}

// Settle implements [link.Routes].
func (c *Connections) Settle(ctx context.Context, conn link.Conn) error {
	err := c.queries().SettleConnection(ctx, gen.SettleConnectionParams{
		OperatorID:   c.operatorID,
		Identity:     conn.StationID,
		ConnectionID: conn.ConnectionID,
		GatewayID:    conn.GatewayID,
	})
	if err != nil {
		return fmt.Errorf("postgres: settle connection: %w", err)
	}

	return nil
}

// End implements [link.Routes].
func (c *Connections) End(ctx context.Context, conn link.Conn) error {
	err := c.queries().EndConnection(ctx, gen.EndConnectionParams{
		OperatorID:   c.operatorID,
		Identity:     conn.StationID,
		ConnectionID: conn.ConnectionID,
		GatewayID:    conn.GatewayID,
	})
	if err != nil {
		return fmt.Errorf("postgres: end connection: %w", err)
	}

	return nil
}

// Close implements [link.Routes].
func (c *Connections) Close(
	ctx context.Context,
	conn link.Conn,
) (bool, error) {
	closed, err := c.queries().CloseConnection(ctx, gen.CloseConnectionParams{
		OperatorID:   c.operatorID,
		Identity:     conn.StationID,
		ConnectionID: conn.ConnectionID,
		GatewayID:    conn.GatewayID,
	})
	if err != nil {
		return false, fmt.Errorf("postgres: close connection: %w", err)
	}

	return closed != noRows, nil
}
