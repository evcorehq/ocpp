package link

import (
	"context"
	"fmt"
	"strings"
	"sync"
)

// wrapRoutes wraps the error of ctx.
const wrapRoutes = "routes: %w"

// Link is the last connection of a station that the core knows: open,
// or closed (docs/adr/0030 section 4). The closed record keeps a late
// message of that connection from opening it again.
type Link struct {
	// Conn is the connection.
	Conn Conn
	// Open is false once the connection closed, its gateway node is gone,
	// or a newer connection replaced it.
	Open bool
	// Ending is true once a core started to end the connection. Its session
	// may be gone, and must not start again.
	Ending bool
}

// Routes keeps the last connection of each station of one operator, open or
// closed. The key is the station identity, compared without regard to case. An
// implementation is safe for concurrent use.
type Routes interface {
	// Link returns the last connection of the station, or an error that
	// wraps ErrOffline when the store has none.
	Link(ctx context.Context, stationID string) (Link, error)
	// Node returns the open connections that the gateway node holds, in
	// no order.
	Node(ctx context.Context, gatewayID string) ([]Conn, error)
	// Connected returns which of the stations have an open connection.
	Connected(
		ctx context.Context,
		stationIDs []string,
	) (map[string]bool, error)
	// Open stores conn as the open connection of its station, in place of
	// any other.
	Open(ctx context.Context, conn Conn) error
	// Settle takes the pending profile of conn away, only when conn is the
	// open connection of its station.
	Settle(ctx context.Context, conn Conn) error
	// End notes that a core ends conn now, only when conn is the open
	// connection of its station. The connection stays open until Close.
	End(ctx context.Context, conn Conn) error
	// Close marks conn closed, only when it is the last connection of its
	// station, so that closing an older connection never touches a newer
	// one. It reports whether it closed an open connection.
	Close(ctx context.Context, conn Conn) (bool, error)
}

// MemoryRoutes is a [Routes] store in memory, for tests and for projects
// that embed the engine. It keeps one record per station. The zero value is
// empty and ready to use.
type MemoryRoutes struct {
	links map[string]Link
	mu    sync.RWMutex
}

var _ Routes = (*MemoryRoutes)(nil)

// Link returns the last connection of the station, or an error that wraps
// ErrOffline when there is none.
func (m *MemoryRoutes) Link(
	ctx context.Context,
	stationID string,
) (Link, error) {
	err := ctx.Err()
	if err != nil {
		return Link{}, fmt.Errorf(wrapRoutes, err)
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	link, ok := m.links[routeKey(stationID)]
	if !ok {
		return Link{}, fmt.Errorf("routes: %q: %w", stationID, ErrOffline)
	}

	return link, nil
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

	for _, link := range m.links {
		if link.Open && link.Conn.GatewayID == gatewayID {
			conns = append(conns, link.Conn)
		}
	}

	return conns, nil
}

// Connected returns which of the stations have an open connection.
func (m *MemoryRoutes) Connected(
	ctx context.Context,
	stationIDs []string,
) (map[string]bool, error) {
	err := ctx.Err()
	if err != nil {
		return nil, fmt.Errorf(wrapRoutes, err)
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	connected := make(map[string]bool)

	for _, stationID := range stationIDs {
		if m.links[routeKey(stationID)].Open {
			connected[stationID] = true
		}
	}

	return connected, nil
}

// Open stores conn as the open connection of its station, in place of any
// other.
func (m *MemoryRoutes) Open(ctx context.Context, conn Conn) error {
	err := ctx.Err()
	if err != nil {
		return fmt.Errorf(wrapRoutes, err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.links == nil {
		m.links = make(map[string]Link)
	}

	m.links[routeKey(conn.StationID)] = Link{
		Conn: conn, Open: true, Ending: false,
	}

	return nil
}

// Settle takes the pending profile of conn away when conn is the open
// connection of its station.
func (m *MemoryRoutes) Settle(ctx context.Context, conn Conn) error {
	_, err := m.change(ctx, conn, func(link *Link) {
		link.Conn.PendingProfile = noProfile
	})

	return err
}

// End notes that a core ends conn now, when conn is the open connection of
// its station.
func (m *MemoryRoutes) End(ctx context.Context, conn Conn) error {
	_, err := m.change(ctx, conn, func(link *Link) { link.Ending = true })

	return err
}

// Close marks conn closed when it is the open connection of its station,
// and reports whether it did.
func (m *MemoryRoutes) Close(ctx context.Context, conn Conn) (bool, error) {
	return m.change(ctx, conn, func(link *Link) { link.Open = false })
}

// change changes the record of conn when conn is the open connection of its
// station, and reports whether it is.
func (m *MemoryRoutes) change(
	ctx context.Context,
	conn Conn,
	edit func(*Link),
) (bool, error) {
	err := ctx.Err()
	if err != nil {
		return false, fmt.Errorf(wrapRoutes, err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	key := routeKey(conn.StationID)

	link, ok := m.links[key]
	if !ok || !link.Open || !sameConnection(link.Conn, conn) {
		return false, nil
	}

	edit(&link)
	m.links[key] = link

	return true, nil
}

// routeKey returns the key of a station identity: the identity in lower
// case, as in the station registry.
func routeKey(stationID string) string {
	return strings.ToLower(stationID)
}
