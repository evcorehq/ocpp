package main

import (
	"context"
	"fmt"
	"time"

	"github.com/evcorehq/ocpp/grpc21/data"
	"github.com/evcorehq/ocpp/link"
	domain "github.com/evcorehq/ocpp21/events"
	"github.com/evcorehq/ocpp21/store"
	"github.com/evcorehq/ocpp21j"
)

// store21 is the store of the OCPP 2.1 engine, of the Data API and of the
// events of its connections.
type store21 interface {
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

// stores21 holds the stores of the OCPP 2.1 engine.
type stores21 struct {
	// Store keeps the Charging Stations, transactions, device models and
	// events.
	Store store21
}

// opened implements connectionEvents.
func (s stores21) opened(ctx context.Context, conn link.Conn) error {
	return s.save(ctx, conn, domain.Connected{Subprotocol: conn.Subprotocol})
}

// closed implements connectionEvents.
func (s stores21) closed(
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
func (s stores21) save(
	ctx context.Context,
	conn link.Conn,
	event domain.Event,
) error {
	identity, err := ocpp21j.NewChargingStationIdentity(conn.StationID)
	if err != nil {
		return fmt.Errorf("connection event: %w", err)
	}

	//nolint:wrapcheck // the store names its faults.
	return s.Store.SaveConnectionEvent(ctx, conn.ConnectionID, domain.Record{
		Identity: identity, Event: event, ReceivedAt: time.Now(),
	})
}
