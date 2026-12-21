//go:build !functional && !integration

package link

import (
	"context"
	"errors"
	"testing"
)

// The connection the routes tests store.
const (
	routeStation  = "CS002"
	routeConn     = "route-conn-1"
	otherConn     = "route-conn-2"
	routeGateway  = "route-gateway"
	routeProtocol = "ocpp1.6"
)

// saveFailed reports an error of Save.
const saveFailed = "Save: %v"

func TestMemoryRoutes(t *testing.T) {
	t.Parallel()

	var routes MemoryRoutes

	ctx := context.Background()

	_, err := routes.Route(ctx, routeStation)
	if !errors.Is(err, ErrOffline) {
		t.Fatalf("Route on empty store: %v, want ErrOffline", err)
	}

	conn := Conn{
		StationID:    routeStation,
		ConnectionID: routeConn,
		GatewayID:    routeGateway,
		Subprotocol:  routeProtocol,
	}

	err = routes.Save(ctx, conn)
	if err != nil {
		t.Fatalf(saveFailed, err)
	}

	got, err := routes.Route(ctx, "cs002")
	if err != nil || got != conn {
		t.Errorf("Route in lower case: %v, %v; want %v", got, err, conn)
	}
}

func TestMemoryRoutes_Delete(t *testing.T) {
	t.Parallel()

	var routes MemoryRoutes

	ctx := context.Background()

	err := routes.Save(ctx, Conn{
		StationID:    routeStation,
		ConnectionID: routeConn,
		GatewayID:    routeGateway,
		Subprotocol:  routeProtocol,
	})
	if err != nil {
		t.Fatalf(saveFailed, err)
	}

	removed, err := routes.Delete(ctx, routeStation, otherConn)
	if err != nil || removed {
		t.Errorf(
			"Delete of another connection: %v, %v; want false",
			removed,
			err,
		)
	}

	removed, err = routes.Delete(ctx, "Cs002", routeConn)
	if err != nil || !removed {
		t.Errorf("Delete: %v, %v; want true", removed, err)
	}
}

func TestMemoryRoutes_CanceledContext(t *testing.T) {
	t.Parallel()

	var routes MemoryRoutes

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := routes.Route(ctx, routeStation)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Route: %v", err)
	}

	err = routes.Save(
		ctx,
		Conn{
			StationID:    routeStation,
			ConnectionID: "",
			GatewayID:    "",
			Subprotocol:  "",
		},
	)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Save: %v", err)
	}

	_, err = routes.Delete(ctx, routeStation, routeConn)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Delete: %v", err)
	}
}
