package main

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/evcorehq/ocpp/grpc16/command"
	"github.com/evcorehq/ocpp/grpc16/data"
	"github.com/evcorehq/ocpp/grpc16/events"
	"github.com/evcorehq/ocpp/link"
	"github.com/evcorehq/ocpp16/chargepoint"
	"github.com/evcorehq/ocpp16/dispatch"
	domain "github.com/evcorehq/ocpp16/events"
	"github.com/evcorehq/ocpp16j"
	commandpb "github.com/evcorehq/ocppapi/ocpp16/command"
	datapb "github.com/evcorehq/ocppapi/ocpp16/data"
	eventspb "github.com/evcorehq/ocppapi/ocpp16/events"
	"github.com/evcorehq/ocppcore/engine"
	"google.golang.org/grpc"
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
	// Events reads the events that Store keeps.
	Events events.Log
}

// register adds the API services of OCPP 1.6 to target, which send their
// commands with sent. The event streams end when stopped is closed.
func (s stores16) register(
	target grpc.ServiceRegistrar,
	sent commands,
	stopped <-chan struct{},
) {
	commandpb.RegisterCommandServiceServer(
		target, command.NewServer(caller16{sent}),
	)
	datapb.RegisterDataServiceServer(target, data.NewServer(s.Store))
	eventspb.RegisterEventsServiceServer(target, events.NewServer(
		openLog[*eventspb.Event]{log: s.Events, stopped: stopped},
	))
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

// caller16 is the Caller of the Command service of OCPP 1.6.
type caller16 struct {
	commands
}

// Call implements command.Caller.
//
//nolint:ireturn // The answer is a CallResult or a CallError.
func (c caller16) Call(
	ctx context.Context,
	chargePoint chargepoint.Identity,
	call ocpp16j.Call,
) (ocpp16j.Message, error) {
	frame, err := json.Marshal(call)
	if err != nil {
		return nil, fmt.Errorf(wrapCommand, err)
	}

	answer, err := c.send(
		ctx,
		engine.OCPP16,
		string(chargePoint),
		frame,
		commandErrors{
			notConnected: command.ErrNotConnected,
			noAnswer:     command.ErrNoAnswer,
			invalid:      command.ErrInvalidCall,
			// OCPP 1.6 has no such rule.
			notAccepted: command.ErrInvalidCall,
		},
	)
	if err != nil {
		return nil, err
	}

	message, err := ocpp16j.Parse(answer)
	if err != nil {
		// Unreachable: the engine parsed the same frame.
		return nil, fmt.Errorf(wrapCommand, err)
	}

	return message, nil
}
