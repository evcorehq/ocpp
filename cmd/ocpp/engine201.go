package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/evcorehq/ocpp/link"
	"github.com/evcorehq/ocpp/session201"
	"github.com/evcorehq/ocpp201/credentials"
	"github.com/evcorehq/ocpp201/decider"
	"github.com/evcorehq/ocpp201/dispatch"
	domain "github.com/evcorehq/ocpp201/events"
	"github.com/evcorehq/ocpp201/grpc/command"
	"github.com/evcorehq/ocpp201/grpc/data"
	"github.com/evcorehq/ocpp201/grpc/events"
	"github.com/evcorehq/ocpp201/store"
	"github.com/evcorehq/ocpp201j"
	commandpb "github.com/evcorehq/ocppapi/ocpp201/command"
	datapb "github.com/evcorehq/ocppapi/ocpp201/data"
	eventspb "github.com/evcorehq/ocppapi/ocpp201/events"
	"github.com/evcorehq/ocppcore"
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

// services201 is the OCPP 2.0.1 engine and its API services.
type services201 struct {
	record *messages
	engine link.Engine
	runner *session201.Runner
	stores stores201
}

// newServices201 composes the OCPP 2.0.1 engine, which sends its frames
// through server.
func newServices201(needed ports, server *link.Server) *services201 {
	kept := needed.OCPP201
	decide := func() decider.Decider { return needed.Deciders().ocpp201 }
	changes := credentials201{
		changes: credentialChanges{stations: needed.Stations},
	}

	record := record201(needed)

	runner := session201.New(session201.Config{
		Store:  needed.Sessions,
		Sender: sender201{server: server},
		Handle: record.received201(checkingSerialNumber(
			needed.Stations, handle201(kept.Store, decide),
		)),
		// Sending asks no Decider.
		Sending: bothSending(
			dispatcher201(kept.Store, nil, nil).Sending,
			session201.SendingFunc(credentials.Sending(changes)),
		),
		Answered: record.answered201(
			session201.AnsweredFunc(credentials.Answered(changes)),
		),
		Lock:    server.Lock,
		Timeout: ocppcore.ResponseTimeout,
		Now:     nil,
	})

	return &services201{
		record: record,
		engine: engine201{
			runner: runner, store: kept.Store, logger: needed.Logger,
		},
		runner: runner,
		stores: kept,
	}
}

// record201 returns the messages of OCPP 2.0.1.
func record201(needed ports) *messages {
	return newMessages(needed, session201.Subprotocol, commandErrors{
		offline:     session201.ErrOffline,
		noAnswer:    session201.ErrNoAnswer,
		invalid:     credentials.ErrInvalidValue,
		notAccepted: dispatch.ErrNotAccepted,
	})
}

// register adds the API services of OCPP 2.0.1 to target. The event streams
// end when stopped is closed.
func (s *services201) register(
	target grpc.ServiceRegistrar,
	stopped <-chan struct{},
) {
	commandpb.RegisterCommandServiceServer(
		target, command.NewServer(caller201{
			runner: s.runner, record: s.record,
		}),
	)
	datapb.RegisterDataServiceServer(target, data.NewServer(s.stores.Store))
	eventspb.RegisterEventsServiceServer(target, events.NewServer(
		openLog[*eventspb.Event]{log: s.stores.Events, stopped: stopped},
	))
}

// bothSending shows a CALL to first, then to second. An error of first ends
// it.
func bothSending(first, second session201.SendingFunc) session201.SendingFunc {
	return func(
		ctx context.Context,
		station ocpp201j.ChargingStationIdentity,
		call ocpp201j.Call,
	) error {
		err := first(ctx, station, call)
		if err != nil {
			return err
		}

		return second(ctx, station, call)
	}
}

func dispatcher201(
	kept store.Store,
	decide decider.Decider,
	now func() time.Time,
) *dispatch.Dispatcher {
	return dispatch.New(dispatch.Config{
		Store: kept, Decider: decide, Now: now,
	})
}

// handle201 answers the CALLs of OCPP 2.0.1 Charging Stations. The clock of
// each answer is the time the gateway took the frame, as in handle16.
func handle201(
	kept store.Store,
	decide func() decider.Decider,
) session201.HandleFunc {
	return func(
		ctx context.Context,
		station ocpp201j.ChargingStationIdentity,
		call ocpp201j.Call,
		receivedAt time.Time,
	) (ocpp201j.Message, error) {
		return dispatcher201(kept, decide(), func() time.Time {
			return receivedAt
		}).HandleCall(ctx, station, call)
	}
}

// engine201 is the OCPP 2.0.1 engine of the gateway link.
type engine201 struct {
	runner *session201.Runner
	store  store201
	logger *slog.Logger
}

// Allows reports whether stationID is an identity of OCPP 2.0.1: up to 48
// characters of an identifierString, without a colon (Part 4, section 3.1.1).
func (engine201) Allows(stationID string) bool {
	_, err := ocpp201j.NewChargingStationIdentity(stationID)

	return err == nil
}

// Open starts the session, then saves the event of the new connection.
func (e engine201) Open(ctx context.Context, conn link.Conn) error {
	current, ok := e.connection(ctx, conn)
	if !ok {
		return nil
	}

	err := e.runner.Open(ctx, current)
	if err != nil {
		return err //nolint:wrapcheck // Runner names its faults.
	}

	return e.saveEvent(ctx, current, domain.Connected{
		Subprotocol: conn.Subprotocol,
	})
}

// Frame passes a frame to the session. A frame that is not OCPP-J is logged
// and dropped, after the session answered it when it could.
func (e engine201) Frame(
	ctx context.Context,
	conn link.Conn,
	frame link.Frame,
) error {
	current, ok := e.connection(ctx, conn)
	if !ok {
		return nil
	}

	err := e.runner.Frame(ctx, current, frame.Data, frame.ReceivedAt)
	if errors.Is(err, session201.ErrMalformed) {
		warnFrame(ctx, e.logger, conn, "malformed frame dropped", err)

		return nil
	}

	//nolint:wrapcheck // Runner names its faults.
	return err
}

// Closed ends the session, then saves the event of the closed connection.
func (e engine201) Closed(
	ctx context.Context,
	conn link.Conn,
	closure link.Closure,
) error {
	current, ok := e.connection(ctx, conn)
	if !ok {
		return nil
	}

	err := e.runner.Closed(ctx, current)
	if err != nil {
		return err //nolint:wrapcheck // Runner names its faults.
	}

	return e.saveEvent(ctx, current, domain.Disconnected{
		Code: closure.Code, Reason: closure.Reason,
	})
}

// connection returns the session connection of a link connection.
//
// The server opens no connection for an identity that Allows refuses. A message
// that still has one is logged and dropped: an error would only make the queue
// deliver it again.
func (e engine201) connection(
	ctx context.Context,
	conn link.Conn,
) (session201.Connection, bool) {
	identity, err := ocpp201j.NewChargingStationIdentity(conn.StationID)
	if err != nil {
		e.logger.WarnContext(ctx, "identity not allowed in OCPP 2.0.1",
			slog.String("station_id", conn.StationID),
			slog.Any(errorKey, err),
		)

		var none session201.Connection

		return none, false
	}

	return session201.Connection{
		Identity: identity, ConnectionId: conn.ConnectionID,
	}, true
}

// saveEvent saves an event of conn. The gateway gives no time for it, so
// it carries the time of the core.
func (e engine201) saveEvent(
	ctx context.Context,
	conn session201.Connection,
	event domain.Event,
) error {
	//nolint:wrapcheck // the store names its faults.
	return e.store.SaveConnectionEvent(ctx, conn.ConnectionId, domain.Record{
		Identity: conn.Identity, Event: event, ReceivedAt: time.Now(),
	})
}

// sender201 writes the frames of the sessions through the gateway link.
type sender201 struct {
	server *link.Server
}

// Send sends frame to the connection, or fails with session201.ErrOffline
// when the connection is no longer the station's open one.
func (s sender201) Send(
	ctx context.Context,
	conn session201.Connection,
	frame []byte,
) error {
	err := sendFrame(
		ctx, s.server, conn.Identity.Value(), conn.ConnectionId, frame,
	)
	if errors.Is(err, link.ErrOffline) {
		return fmt.Errorf(wrapRunner, session201.ErrOffline, err)
	}

	return err
}

// caller201 is the Caller of the Command service: it sends each command
// through the station's session.
type caller201 struct {
	record *messages
	runner *session201.Runner
}

// Call maps the errors of the session to the ones of the Command service: no
// open connection gives command.ErrNotConnected (Unavailable), no answer in
// time gives command.ErrNoAnswer (DeadlineExceeded), a password or profile
// that may not be sent gives command.ErrInvalidCall (InvalidArgument), and a
// station that is not accepted gives command.ErrNotAccepted
// (FailedPrecondition). The error of ctx passes as it is.
//
//nolint:ireturn // The answer is a CallResult or a CallError.
func (c caller201) Call(
	ctx context.Context,
	station ocpp201j.ChargingStationIdentity,
	call ocpp201j.Call,
) (ocpp201j.Message, error) {
	answer, err := c.record.sent201(ctx, station, call,
		func(ctx context.Context) (ocpp201j.Message, error) {
			return c.runner.Call(ctx, station, call)
		},
	)

	switch {
	case errors.Is(err, session201.ErrOffline):
		return nil, fmt.Errorf(wrapRunner, command.ErrNotConnected, err)
	case errors.Is(err, credentials.ErrInvalidValue):
		return nil, fmt.Errorf(wrapRunner, command.ErrInvalidCall, err)
	case errors.Is(err, dispatch.ErrNotAccepted):
		return nil, fmt.Errorf(wrapRunner, command.ErrNotAccepted, err)
	case errors.Is(err, session201.ErrNoAnswer):
		return nil, fmt.Errorf(wrapRunner, command.ErrNoAnswer, err)
	case err != nil:
		return nil, fmt.Errorf("command: %w", err)
	default:
		return answer, nil
	}
}
