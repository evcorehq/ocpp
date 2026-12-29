package main

import (
	"context"
	"time"

	"github.com/evcorehq/ocpp/grpc16/data"
	"github.com/evcorehq/ocpp/link"
	"github.com/evcorehq/ocpp16/chargepoint"
	"github.com/evcorehq/ocpp16/dispatch"
	domain "github.com/evcorehq/ocpp16/events"
)

// store16 is the store of the OCPP 1.6 engine, of the Data API and of the
// events of its connections.
type store16 interface {
	dispatch.Store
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

// stores16 holds the stores of the OCPP 1.6 engine.
type stores16 struct {
	// Store keeps the Charge Points, transactions and events.
	Store store16
}

// opened implements connectionEvents.
func (s stores16) opened(ctx context.Context, conn link.Conn) error {
	return s.save(ctx, conn, chargepoint.Connected{
		Identity:    chargepoint.Identity(conn.StationID),
		Subprotocol: conn.Subprotocol,
	})
}

// closed implements connectionEvents.
func (s stores16) closed(
	ctx context.Context,
	conn link.Conn,
	closure link.Closure,
) error {
	return s.save(ctx, conn, chargepoint.Disconnected{
		Identity: chargepoint.Identity(conn.StationID),
		Code:     closure.Code,
		Reason:   closure.Reason,
	})
}

// save saves an event of conn. The gateway gives no time for it, so it carries
// the time of the core.
func (s stores16) save(
	ctx context.Context,
	conn link.Conn,
	event domain.Event,
) error {
	//nolint:wrapcheck // the store names its faults.
	return s.Store.SaveConnectionEvent(ctx, conn.ConnectionID, domain.Record{
		Event: event, ReceivedAt: time.Now(),
	})
}
