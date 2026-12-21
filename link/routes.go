package link

import (
	"context"
	"fmt"
	"strings"
	"sync"
)

// wrapRoutes wraps the error of ctx.
const wrapRoutes = "routes: %w"

// MemoryRoutes is a [Routes] store in memory, for tests and for the M1
// core. The zero value is empty and ready to use.
type MemoryRoutes struct {
	routes map[string]Conn
	mu     sync.RWMutex
}

var _ Routes = (*MemoryRoutes)(nil)

// Route returns the open connection of the station, or an error that wraps
// ErrOffline.
func (m *MemoryRoutes) Route(
	ctx context.Context,
	stationID string,
) (Conn, error) {
	err := ctx.Err()
	if err != nil {
		return Conn{}, fmt.Errorf(wrapRoutes, err)
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	conn, ok := m.routes[routeKey(stationID)]
	if !ok {
		return Conn{}, fmt.Errorf("routes: %q: %w", stationID, ErrOffline)
	}

	return conn, nil
}

// Node returns the open connections that the gateway node holds, in no
// order.
func (m *MemoryRoutes) Node(
	ctx context.Context,
	gatewayID string,
) ([]Conn, error) {
	err := ctx.Err()
	if err != nil {
		return nil, fmt.Errorf(wrapRoutes, err)
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	var conns []Conn

	for _, conn := range m.routes {
		if conn.GatewayID == gatewayID {
			conns = append(conns, conn)
		}
	}

	return conns, nil
}

// Save stores conn as the open connection of its station, in place of any
// other.
func (m *MemoryRoutes) Save(ctx context.Context, conn Conn) error {
	err := ctx.Err()
	if err != nil {
		return fmt.Errorf(wrapRoutes, err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.routes == nil {
		m.routes = make(map[string]Conn)
	}

	m.routes[routeKey(conn.StationID)] = conn

	return nil
}

// Delete removes the route of the station when its ConnectionID equals
// connectionID, and reports whether it removed one.
func (m *MemoryRoutes) Delete(
	ctx context.Context,
	stationID, connectionID string,
) (bool, error) {
	err := ctx.Err()
	if err != nil {
		return false, fmt.Errorf(wrapRoutes, err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	key := routeKey(stationID)

	conn, ok := m.routes[key]
	if !ok || conn.ConnectionID != connectionID {
		return false, nil
	}

	delete(m.routes, key)

	return true, nil
}

// routeKey returns the key of a station identity: the identity in lower
// case, as in the station registry.
func routeKey(stationID string) string {
	return strings.ToLower(stationID)
}
