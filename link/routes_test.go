//go:build !functional && !integration

package link

import (
	"context"
	"errors"
	"maps"
	"strings"
	"testing"
)

// The connections the routes tests store.
const (
	routeStation  = "CS002"
	routeConn     = "019b4000-0000-7000-8000-00000000000a"
	otherConn     = "019b4000-0000-7000-8000-00000000000b"
	routeGateway  = "route-gateway"
	routeProtocol = "ocpp1.6"
)

// openFailed reports an error of Open.
const openFailed = "Open: %v"

func routeConnOf(connID string) Conn {
	return Conn{
		StationID:      routeStation,
		ConnectionID:   connID,
		GatewayID:      routeGateway,
		BootID:         otherConn,
		Subprotocol:    routeProtocol,
		PendingProfile: noProfile,
	}
}

func TestMemoryRoutes_Link(t *testing.T) {
	t.Parallel()

	var routes MemoryRoutes

	ctx := context.Background()

	_, err := routes.Link(ctx, routeStation)
	if !errors.Is(err, ErrOffline) {
		t.Fatalf("Link on empty store: %v, want ErrOffline", err)
	}

	err = routes.Open(ctx, routeConnOf(routeConn))
	if err != nil {
		t.Fatalf(openFailed, err)
	}

	got, err := routes.Link(ctx, "cs002")
	if err != nil || !got.Open || got.Conn != routeConnOf(routeConn) {
		t.Errorf("Link in lower case: %v, %v", got, err)
	}
}

func TestMemoryRoutes_Close(t *testing.T) {
	t.Parallel()

	var routes MemoryRoutes

	ctx := context.Background()

	err := routes.Open(ctx, routeConnOf(routeConn))
	if err != nil {
		t.Fatalf(openFailed, err)
	}

	// Another connection, the open one, then the open one again.
	steps := []struct {
		connID string
		want   bool
	}{
		{connID: otherConn, want: false},
		{connID: routeConn, want: true},
		{connID: routeConn, want: false},
	}

	for _, step := range steps {
		closed, err := routes.Close(ctx, routeConnOf(step.connID))
		if err != nil || closed != step.want {
			t.Errorf("Close %s: %v, %v; want %v",
				step.connID, closed, err, step.want)
		}
	}

	got, err := routes.Link(ctx, routeStation)
	if err != nil || got.Open {
		t.Errorf("Link after Close: %v, %v; want a closed record", got, err)
	}
}

func TestMemoryRoutes_Node(t *testing.T) {
	t.Parallel()

	var routes MemoryRoutes

	ctx := context.Background()

	err := routes.Open(ctx, routeConnOf(routeConn))
	if err != nil {
		t.Fatalf(openFailed, err)
	}

	conns, err := routes.Node(ctx, routeGateway)
	if err != nil || len(conns) != oneRoute {
		t.Errorf("Node: %v, %v; want one connection", conns, err)
	}

	_, _ = routes.Close(ctx, routeConnOf(routeConn))

	conns, err = routes.Node(ctx, routeGateway)
	if err != nil || len(conns) != noRoutes {
		t.Errorf("Node after Close: %v, %v; want none", conns, err)
	}
}

// Counts of connections.
const (
	noRoutes = 0
	oneRoute = 1
)

func TestMemoryRoutes_CanceledContext(t *testing.T) {
	t.Parallel()

	var routes MemoryRoutes

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := routes.Link(ctx, routeStation)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Link: %v", err)
	}

	_, err = routes.Node(ctx, routeGateway)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Node: %v", err)
	}

	_, err = routes.Connected(ctx, nil)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Connected: %v", err)
	}

	err = routes.Open(ctx, routeConnOf(routeConn))
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Open: %v", err)
	}

	_, err = routes.Close(ctx, routeConnOf(routeConn))
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Close: %v", err)
	}
}

func TestMemoryRoutes_Connected(t *testing.T) {
	t.Parallel()

	var routes MemoryRoutes

	conn := routeConnOf(routeConn)

	err := routes.Open(t.Context(), conn)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	asked := strings.ToLower(conn.StationID)

	got, err := routes.Connected(t.Context(), []string{asked, "CS404"})
	if err != nil || !maps.Equal(got, map[string]bool{asked: true}) {
		t.Errorf("Connected = %v, %v; want %s only", got, err, asked)
	}
}
