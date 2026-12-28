package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/evcorehq/ocpp/grpc16/command"
	"github.com/evcorehq/ocpp/grpc16/data"
	"github.com/evcorehq/ocpp/grpc16/events"
	"github.com/evcorehq/ocpp/link"
	"github.com/evcorehq/ocpp/session16"
	"github.com/evcorehq/ocpp16/chargepoint"
	"github.com/evcorehq/ocpp16/credentials"
	"github.com/evcorehq/ocpp16/decider"
	"github.com/evcorehq/ocpp16/dispatch"
	domain "github.com/evcorehq/ocpp16/events"
	"github.com/evcorehq/ocpp16j"
	commandpb "github.com/evcorehq/ocppapi/ocpp16/command"
	datapb "github.com/evcorehq/ocppapi/ocpp16/data"
	eventspb "github.com/evcorehq/ocppapi/ocpp16/events"
	"github.com/evcorehq/ocppcore"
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

// services16 is the OCPP 1.6 engine and its API services.
type services16 struct {
	record *messages
	engine link.Engine
	caller *credentials.Caller
	stores stores16
}

// newServices16 composes the OCPP 1.6 engine, which sends its frames through
// server.
func newServices16(needed ports, server *link.Server) *services16 {
	changes := credentials16{
		changes: credentialChanges{stations: needed.Stations},
	}
	kept := needed.OCPP16
	decide := func() decider.Decider { return needed.Deciders().ocpp16 }

	record := record16(needed)

	runner := session16.New(session16.Config{
		Store:  needed.Sessions,
		Sender: sender16{server: server},
		Handle: record.received16(handle16(kept.Store, decide)),
		Answered: record.answered16(
			session16.AnsweredFunc(credentials.Answered(changes)),
		),
		Lock:    server.Lock,
		Timeout: ocppcore.ResponseTimeout,
		Now:     nil,
	})

	return &services16{
		record: record,
		engine: engine16{
			runner: runner, store: kept.Store, logger: needed.Logger,
		},
		caller: credentials.NewCaller(runner, changes),
		stores: kept,
	}
}

// record16 returns the messages of OCPP 1.6.
func record16(needed ports) *messages {
	return newMessages(needed, session16.Subprotocol, commandErrors{
		offline:     session16.ErrOffline,
		noAnswer:    session16.ErrNoAnswer,
		invalid:     credentials.ErrInvalidValue,
		notAccepted: nil,
	})
}

// register adds the API services of OCPP 1.6 to target. The event streams end
// when stopped is closed.
func (s *services16) register(
	target grpc.ServiceRegistrar,
	stopped <-chan struct{},
) {
	commandpb.RegisterCommandServiceServer(
		target, command.NewServer(caller16{sender: s.caller, record: s.record}),
	)
	datapb.RegisterDataServiceServer(target, data.NewServer(s.stores.Store))
	eventspb.RegisterEventsServiceServer(target, events.NewServer(
		openLog[*eventspb.Event]{log: s.stores.Events, stopped: stopped},
	))
}

// handle16 answers the CALLs of OCPP 1.6 Charge Points. Each frame gets a
// Dispatcher whose clock is the frame's time of receipt, so a Heartbeat
// answer and a StatusNotification carry the time the gateway took the
// frame.
func handle16(
	store dispatch.Store,
	decide func() decider.Decider,
) session16.HandleFunc {
	return func(
		ctx context.Context,
		chargePoint chargepoint.Identity,
		call ocpp16j.Call,
		receivedAt time.Time,
	) (ocpp16j.Message, error) {
		dispatcher := dispatch.New(dispatch.Config{
			Store:   store,
			Decider: decide(),
			Now:     func() time.Time { return receivedAt },
		})

		return dispatcher.HandleCall(ctx, chargePoint, call)
	}
}

// engine16 is the OCPP 1.6 engine of the gateway link.
type engine16 struct {
	runner *session16.Runner
	store  store16
	logger *slog.Logger
}

// Allows accepts every identity: OCPP-J 1.6 section 3.1.1 limits only its use
// in the URL, which the gateway decoded.
func (engine16) Allows(string) bool {
	return true
}

// Open starts the session, then saves the event of the new connection.
func (e engine16) Open(ctx context.Context, conn link.Conn) error {
	err := e.runner.Open(ctx, connection16(conn))
	if err != nil {
		return err //nolint:wrapcheck // Runner names its faults.
	}

	return e.saveEvent(ctx, conn, chargepoint.Connected{
		Identity:    chargepoint.Identity(conn.StationID),
		Subprotocol: conn.Subprotocol,
	})
}

// Frame passes a frame to the session. A frame that is not OCPP-J is
// logged and dropped, after the session answered it when it could.
func (e engine16) Frame(
	ctx context.Context,
	conn link.Conn,
	frame link.Frame,
) error {
	err := e.runner.Frame(ctx, connection16(conn), frame.Data, frame.ReceivedAt)
	if errors.Is(err, session16.ErrMalformed) {
		warnFrame(ctx, e.logger, conn, "malformed frame dropped", err)

		return nil
	}

	//nolint:wrapcheck // Runner names its faults.
	return err
}

// Closed ends the session, then saves the event of the closed connection.
func (e engine16) Closed(
	ctx context.Context,
	conn link.Conn,
	closure link.Closure,
) error {
	err := e.runner.Closed(ctx, connection16(conn))
	if err != nil {
		return err //nolint:wrapcheck // Runner names its faults.
	}

	return e.saveEvent(ctx, conn, chargepoint.Disconnected{
		Identity: chargepoint.Identity(conn.StationID),
		Code:     closure.Code,
		Reason:   closure.Reason,
	})
}

// saveEvent saves an event of conn. The gateway gives no time for it, so
// it carries the time of the core.
func (e engine16) saveEvent(
	ctx context.Context,
	conn link.Conn,
	event domain.Event,
) error {
	//nolint:wrapcheck // the store names its faults.
	return e.store.SaveConnectionEvent(ctx, conn.ConnectionID, domain.Record{
		Event: event, ReceivedAt: time.Now(),
	})
}

// connection16 returns the session connection of a link connection.
func connection16(conn link.Conn) session16.Connection {
	return session16.Connection{
		Identity:     conn.StationID,
		ConnectionId: conn.ConnectionID,
	}
}

// sender16 writes the frames of the sessions through the gateway link.
type sender16 struct {
	server *link.Server
}

// Send sends frame to the connection, or fails with session16.ErrOffline
// when the connection is no longer the station's open one.
func (s sender16) Send(
	ctx context.Context,
	conn session16.Connection,
	frame []byte,
) error {
	err := sendFrame(ctx, s.server, conn.Identity, conn.ConnectionId, frame)
	if errors.Is(err, link.ErrOffline) {
		return fmt.Errorf(wrapRunner, session16.ErrOffline, err)
	}

	return err
}

// caller16 is the Caller of the Command service: it sends each command
// through the station's session.
type caller16 struct {
	record *messages
	sender credentials.Sender
}

// Call maps the errors of the session to the ones of the Command
// service: no open connection gives command.ErrNotConnected (Unavailable),
// no answer in time gives command.ErrNoAnswer (DeadlineExceeded), a value
// that breaks the spec gives command.ErrInvalidCall (InvalidArgument). The
// error of ctx passes as it is.
//
//nolint:ireturn // The answer is a CallResult or a CallError.
func (c caller16) Call(
	ctx context.Context,
	chargePoint chargepoint.Identity,
	call ocpp16j.Call,
) (ocpp16j.Message, error) {
	answer, err := c.record.sent16(ctx, chargePoint, call,
		func(ctx context.Context) (ocpp16j.Message, error) {
			return c.sender.Call(ctx, chargePoint, call)
		},
	)

	switch {
	case errors.Is(err, session16.ErrOffline):
		return nil, fmt.Errorf(wrapRunner, command.ErrNotConnected, err)
	case errors.Is(err, credentials.ErrInvalidValue):
		return nil, fmt.Errorf(wrapRunner, command.ErrInvalidCall, err)
	case errors.Is(err, session16.ErrNoAnswer):
		return nil, fmt.Errorf(wrapRunner, command.ErrNoAnswer, err)
	case err != nil:
		return nil, fmt.Errorf("command: %w", err)
	default:
		return answer, nil
	}
}
