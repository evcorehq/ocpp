package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/evcorehq/ocpp/apiserver"
	"github.com/evcorehq/ocpp/link"
	"github.com/evcorehq/ocpp21/credentials"
	"github.com/evcorehq/ocpp21/decider"
	"github.com/evcorehq/ocpp21/dispatch"
	domain "github.com/evcorehq/ocpp21/events"
	"github.com/evcorehq/ocpp21/grpc/command"
	"github.com/evcorehq/ocpp21/grpc/data"
	"github.com/evcorehq/ocpp21/grpc/events"
	"github.com/evcorehq/ocpp21/session"
	"github.com/evcorehq/ocpp21/store"
	"github.com/evcorehq/ocpp21j"
	commandpb "github.com/evcorehq/ocppapi/ocpp21/command"
	datapb "github.com/evcorehq/ocppapi/ocpp21/data"
	eventspb "github.com/evcorehq/ocppapi/ocpp21/events"
	"github.com/evcorehq/ocppcore"
	"google.golang.org/grpc"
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

// config21 holds the ports of the OCPP 2.1 engine.
type config21 struct {
	// Store keeps the Charging Stations, transactions, device models and
	// events.
	Store store21
	// Events reads the events that Store keeps.
	Events events.Log
	// Decider gives the business answers of the CSMS. Nil: the spec
	// fallback answers (ADR 0017).
	Decider decider.Decider
}

// services21 is the OCPP 2.1 engine and its API services.
type services21 struct {
	record *messages
	engine link.Engine
	runner *session.Runner
	config config21
}

// newServices21 composes the OCPP 2.1 engine, which sends its frames
// through server.
func newServices21(config coreConfig, server *link.Server) *services21 {
	ports := config.OCPP21
	changes := credentials21{
		changes: credentialChanges{stations: config.Stations},
	}

	record := record21(config.Record, config.Logger)

	runner := session.New(session.Config{
		Store:  config.Sessions,
		Sender: sender21{server: server},
		Handle: record.received21(checkingSerialNumber21(
			config.Stations, handle21(ports.Store, ports.Decider),
		)),
		HandleSend: handleSend21(ports.Store, record),
		Sending: bothSending21(
			dispatcher21(ports.Store, ports.Decider, nil).Sending,
			credentials.Sending(changes),
		),
		Check:    dispatch.CheckResponse,
		Answered: record.answered21(credentials.Answered(changes)),
		Lock:     config.Queue.LockStation,
		Timeout:  ocppcore.ResponseTimeout,
		Now:      nil,
	})

	return &services21{
		record: record,
		engine: engine21{
			runner: runner, store: ports.Store, logger: config.Logger,
		},
		runner: runner,
		config: ports,
	}
}

// record21 returns the messages of OCPP 2.1.
func record21(record apiserver.Telemetry, logger *slog.Logger) *messages {
	return newMessages(record, logger, session.Subprotocol, commandErrors{
		offline:     session.ErrOffline,
		noAnswer:    session.ErrNoAnswer,
		invalid:     credentials.ErrInvalidValue,
		notAccepted: dispatch.ErrNotAccepted,
	})
}

// register adds the API services of OCPP 2.1 to server. The event streams
// end when stopped is closed.
func (s *services21) register(
	server *grpc.Server,
	stopped <-chan struct{},
) {
	commandpb.RegisterCommandServiceServer(
		server, command.NewServer(caller21{
			runner: s.runner, record: s.record,
		}),
	)
	datapb.RegisterDataServiceServer(server, data.NewServer(s.config.Store))
	eventspb.RegisterEventsServiceServer(server, events.NewServer(
		openLog[*eventspb.Event]{log: s.config.Events, stopped: stopped},
	))
}

// bothSending21 shows a CALL to first, then to second. An error of first ends
// it.
func bothSending21(first, second session.SendingFunc) session.SendingFunc {
	return func(
		ctx context.Context,
		station ocpp21j.ChargingStationIdentity,
		call ocpp21j.Call,
	) error {
		err := first(ctx, station, call)
		if err != nil {
			return err
		}

		return second(ctx, station, call)
	}
}

func dispatcher21(
	kept store.Store,
	decide decider.Decider,
	now func() time.Time,
) *dispatch.Dispatcher {
	return dispatch.New(dispatch.Config{
		Store: kept, Decider: decide, Now: now,
	})
}

// handle21 answers the CALLs of OCPP 2.1 Charging Stations. The clock of
// each answer is the time the gateway took the frame, as in handle16.
func handle21(kept store.Store, decide decider.Decider) session.HandleFunc {
	return func(
		ctx context.Context,
		station ocpp21j.ChargingStationIdentity,
		call ocpp21j.Call,
		receivedAt time.Time,
	) (ocpp21j.Message, error) {
		return dispatcher21(kept, decide, func() time.Time {
			return receivedAt
		}).HandleCall(ctx, station, call)
	}
}

// handleSend21 takes the SEND messages of OCPP 2.1 Charging Stations. One that
// breaks the spec is logged and dropped: a SEND message gets no answer (Part 4,
// section 4.2.4).
func handleSend21(kept store.Store, record *messages) session.SendFunc {
	return func(
		ctx context.Context,
		station ocpp21j.ChargingStationIdentity,
		message ocpp21j.Send,
		receivedAt time.Time,
	) error {
		return record.take(ctx, sendMessage21(station, message),
			func(ctx context.Context) (bool, error) {
				err := dispatcher21(kept, nil, func() time.Time {
					return receivedAt
				}).HandleSend(ctx, station, message)

				_, isFault := errors.AsType[*ocpp21j.PayloadError](err)

				//nolint:wrapcheck // Dispatcher names its faults.
				return isFault || errors.Is(err, dispatch.ErrSendRefused), err
			},
		)
	}
}

// engine21 is the OCPP 2.1 engine of the gateway link.
type engine21 struct {
	runner *session.Runner
	store  store21
	logger *slog.Logger
}

// Allows reports whether stationID is an identity of OCPP 2.1: up to 48
// characters of an identifierString, without a colon (Part 4, section 3.1.1).
func (engine21) Allows(stationID string) bool {
	_, err := ocpp21j.NewChargingStationIdentity(stationID)

	return err == nil
}

// Open starts the session, then saves the event of the new connection.
func (e engine21) Open(ctx context.Context, conn link.Conn) error {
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
// and dropped, after the session answered it when it could. A CALLRESULTERROR
// is logged: it ends no CALL (Part 4, section 4.2.3).
func (e engine21) Frame(
	ctx context.Context,
	conn link.Conn,
	frame link.Frame,
) error {
	current, ok := e.connection(ctx, conn)
	if !ok {
		return nil
	}

	err := e.runner.Frame(ctx, current, frame.Data, frame.ReceivedAt)

	switch {
	case errors.Is(err, session.ErrMalformed):
		warnFrame(ctx, e.logger, conn, "malformed frame dropped", err)
	case errors.Is(err, session.ErrResultRefused):
		warnFrame(
			ctx, e.logger, conn, "the station refused a CALLRESULT", err,
		)
	default:
		return err //nolint:wrapcheck // Runner names its faults.
	}

	return nil
}

// Closed ends the session, then saves the event of the closed connection.
func (e engine21) Closed(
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
func (e engine21) connection(
	ctx context.Context,
	conn link.Conn,
) (session.Connection, bool) {
	identity, err := ocpp21j.NewChargingStationIdentity(conn.StationID)
	if err != nil {
		warnFrame(ctx, e.logger, conn, "identity not allowed in OCPP 2.1", err)

		var none session.Connection

		return none, false
	}

	return session.Connection{
		Identity: identity, ConnectionId: conn.ConnectionID,
	}, true
}

// saveEvent saves an event of conn. The gateway gives no time for it, so
// it carries the time of the core.
func (e engine21) saveEvent(
	ctx context.Context,
	conn session.Connection,
	event domain.Event,
) error {
	//nolint:wrapcheck // the store names its faults.
	return e.store.SaveConnectionEvent(ctx, conn.ConnectionId, domain.Record{
		Identity: conn.Identity, Event: event, ReceivedAt: time.Now(),
	})
}

// sender21 writes the frames of the sessions through the gateway link.
type sender21 struct {
	server *link.Server
}

// Send sends frame to the connection, or fails with session.ErrOffline
// when the connection is no longer the station's open one.
func (s sender21) Send(
	ctx context.Context,
	conn session.Connection,
	frame []byte,
) error {
	err := sendFrame(
		ctx, s.server, conn.Identity.Value(), conn.ConnectionId, frame,
	)
	if errors.Is(err, link.ErrOffline) {
		return fmt.Errorf(wrapRunner, session.ErrOffline, err)
	}

	return err
}

// caller21 is the Caller of the Command service: it sends each command
// through the station's session.
type caller21 struct {
	record *messages
	runner *session.Runner
}

// Call maps the errors of the session to the ones of the Command service: no
// open connection gives command.ErrNotConnected (Unavailable), no answer in
// time gives command.ErrNoAnswer (DeadlineExceeded), a password or profile
// that may not be sent gives command.ErrInvalidCall (InvalidArgument), and a
// station that is not accepted gives command.ErrNotAccepted
// (FailedPrecondition). The error of ctx passes as it is.
//
//nolint:ireturn // The answer is a CallResult or a CallError.
func (c caller21) Call(
	ctx context.Context,
	station ocpp21j.ChargingStationIdentity,
	call ocpp21j.Call,
) (ocpp21j.Message, error) {
	answer, err := c.record.sent21(ctx, station, call,
		func(ctx context.Context) (ocpp21j.Message, error) {
			return c.runner.Call(ctx, station, call)
		},
	)

	switch {
	case errors.Is(err, session.ErrOffline):
		return nil, fmt.Errorf(wrapRunner, command.ErrNotConnected, err)
	case errors.Is(err, credentials.ErrInvalidValue):
		return nil, fmt.Errorf(wrapRunner, command.ErrInvalidCall, err)
	case errors.Is(err, dispatch.ErrNotAccepted):
		return nil, fmt.Errorf(wrapRunner, command.ErrNotAccepted, err)
	case errors.Is(err, session.ErrNoAnswer):
		return nil, fmt.Errorf(wrapRunner, command.ErrNoAnswer, err)
	case err != nil:
		return nil, fmt.Errorf("command: %w", err)
	default:
		return answer, nil
	}
}
