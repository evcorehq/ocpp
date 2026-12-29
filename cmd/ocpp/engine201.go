package main

import (
	"context"
	"fmt"
	"time"

	"github.com/evcorehq/ocpp/grpc201/data"
	"github.com/evcorehq/ocpp/link"
	domain "github.com/evcorehq/ocpp201/events"
	"github.com/evcorehq/ocpp201/store"
	"github.com/evcorehq/ocpp201j"
)

// store201 is the store of the OCPP 2.0.1 engine, of the Data API and of the
// events of its connections.
type store201 interface {
	store.Store
	// Reader reads the same state for the Data API.
	data.Reader
	// SaveConnectionEvent saves the event of a connection that opened or
	// closed, once for each connection.
	SaveConnectionEvent(
		ctx context.Context,
		connectionID string,
		record domain.Record,
	) error
}

// stores201 holds the stores of the OCPP 2.0.1 engine.
type stores201 struct {
	// Store keeps the Charging Stations, transactions, device models and
	// events.
	Store store201
}

// opened implements connectionEvents.
func (s stores201) opened(ctx context.Context, conn link.Conn) error {
	return s.save(ctx, conn, domain.Connected{Subprotocol: conn.Subprotocol})
}

// closed implements connectionEvents.
func (s stores201) closed(
	ctx context.Context,
	conn link.Conn,
	closure link.Closure,
) error {
	return s.save(ctx, conn, domain.Disconnected{
		Code: closure.Code, Reason: closure.Reason,
	})
}

// save saves an event of conn. The gateway gives no time for it, so it carries
// the time of the core.
func (s stores201) save(
	ctx context.Context,
	conn link.Conn,
	event domain.Event,
) error {
	identity, err := ocpp201j.NewChargingStationIdentity(conn.StationID)
	if err != nil {
		return fmt.Errorf("connection event: %w", err)
	}

	//nolint:wrapcheck // the store names its faults.
	return s.Store.SaveConnectionEvent(ctx, conn.ConnectionID, domain.Record{
		Identity: identity, Event: event, ReceivedAt: time.Now(),
	})
}
