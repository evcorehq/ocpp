package main

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/evcorehq/ocpp/grpc201/command"
	"github.com/evcorehq/ocpp/grpc201/data"
	"github.com/evcorehq/ocpp/grpc201/events"
	"github.com/evcorehq/ocpp/link"
	domain "github.com/evcorehq/ocpp201/events"
	"github.com/evcorehq/ocpp201/store"
	"github.com/evcorehq/ocpp201j"
	commandpb "github.com/evcorehq/ocppapi/ocpp201/command"
	datapb "github.com/evcorehq/ocppapi/ocpp201/data"
	eventspb "github.com/evcorehq/ocppapi/ocpp201/events"
	"github.com/evcorehq/ocppcore/engine"
	"google.golang.org/grpc"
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
	// Events reads the events that Store keeps.
	Events events.Log
}

// register adds the API services of OCPP 2.0.1 to target, which send their
// commands with sent. The event streams end when stopped is closed.
func (s stores201) register(
	target grpc.ServiceRegistrar,
	sent commands,
	stopped <-chan struct{},
) {
	commandpb.RegisterCommandServiceServer(
		target, command.NewServer(caller201{sent}),
	)
	datapb.RegisterDataServiceServer(target, data.NewServer(s.Store))
	eventspb.RegisterEventsServiceServer(target, events.NewServer(
		openLog[*eventspb.Event]{log: s.Events, stopped: stopped},
	))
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

// caller201 is the Caller of the Command service of OCPP 2.0.1.
type caller201 struct {
	commands
}

// Call implements command.Caller.
//
//nolint:ireturn // The answer is a CallResult or a CallError.
func (c caller201) Call(
	ctx context.Context,
	station ocpp201j.ChargingStationIdentity,
	call ocpp201j.Call,
) (ocpp201j.Message, error) {
	frame, err := json.Marshal(call)
	if err != nil {
		return nil, fmt.Errorf(wrapCommand, err)
	}

	answer, err := c.send(
		ctx,
		engine.OCPP201,
		station.Value(),
		frame,
		commandErrors{
			notConnected: command.ErrNotConnected,
			noAnswer:     command.ErrNoAnswer,
			invalid:      command.ErrInvalidCall,
			notAccepted:  command.ErrNotAccepted,
		},
	)
	if err != nil {
		return nil, err
	}

	message, err := ocpp201j.Parse(answer)
	if err != nil {
		// Unreachable: the engine parsed the same frame.
		return nil, fmt.Errorf(wrapCommand, err)
	}

	return message, nil
}
