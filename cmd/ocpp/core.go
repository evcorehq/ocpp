package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/evcorehq/ocpp-gateway/queue"
	"github.com/evcorehq/ocpp/admin"
	"github.com/evcorehq/ocpp/link"
	"github.com/evcorehq/ocpp/registry"
	"github.com/evcorehq/ocpp16/chargepoint"
	"github.com/evcorehq/ocpp16/credentials"
	"github.com/evcorehq/ocpp16/decider"
	"github.com/evcorehq/ocpp16/dispatch"
	domain "github.com/evcorehq/ocpp16/events"
	"github.com/evcorehq/ocpp16/grpc/command"
	"github.com/evcorehq/ocpp16/grpc/data"
	"github.com/evcorehq/ocpp16/grpc/events"
	"github.com/evcorehq/ocpp16/session"
	"github.com/evcorehq/ocpp16j"
	adminpb "github.com/evcorehq/ocppapi/admin"
	commandpb "github.com/evcorehq/ocppapi/ocpp16/command"
	datapb "github.com/evcorehq/ocppapi/ocpp16/data"
	eventspb "github.com/evcorehq/ocppapi/ocpp16/events"
	"github.com/evcorehq/ocppcore"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

// nodeCheckInterval is how often the core looks for gateway nodes that
// stopped beating or restarted. A node beats every 10 seconds (ADR 0030
// section 5).
const nodeCheckInterval = 10 * time.Second

// receivers is how many receivers take gateway messages from the queue at
// once. The queue keeps the order of each station across receivers.
//
// Known bound (M2): a receiver holds its message while the Decider
// answers, so four stations that wait on the Decider stall the other
// stations of this instance for up to the Decider deadline.
const receivers = 4

// errorKey is the log key of an error.
const errorKey = "error"

// wrapRunner is the error format of the session runner adapters.
const wrapRunner = "%w: %w"

// core is the composed core program: the core side of the gateway
// contract, the OCPP 1.6 engine behind it, and the API services.
type core struct {
	link *link.Server
	// caller sends the commands of OCPP 1.6.
	caller *credentials.Caller
	admin  *admin.Server
	events events.Log
	// data reads what the stations of OCPP 1.6 reported.
	data   data.Reader
	health *health.Server
	// stopped is closed when serve ends, and ends the event streams.
	stopped chan struct{}
	logger  *slog.Logger
}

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

// coreConfig holds what newCore composes.
type coreConfig struct {
	// Queue is the core end of the queue port.
	Queue queue.Core
	// Stations is the station registry.
	Stations registry.Store
	// Routes keeps the last connection of each station.
	Routes link.Routes
	// Sessions keeps the OCPP-J session of each connected station.
	Sessions ocppcore.SessionStore
	// Store16 keeps the Charge Points, transactions and events of OCPP 1.6.
	Store16 store16
	// Events16 reads the events of OCPP 1.6 that Store16 keeps.
	Events16 events.Log
	// Decider gives the business answers of the CSMS. Nil: the spec
	// fallback answers (ADR 0017).
	Decider decider.Decider
	// Logger takes the faults that no caller sees.
	Logger *slog.Logger
}

// newCore composes the core on the stores of config.
func newCore(config coreConfig) *core {
	server := &link.Server{
		Queue:    config.Queue,
		Registry: config.Stations,
		Routes:   config.Routes,
		Engines:  nil,
		Now:      nil,
	}

	changes := credentials16{stations: config.Stations}

	runner := session.New(session.Config{
		Store:    config.Sessions,
		Sender:   linkSender{server: server},
		Handle:   handle16(config.Store16, config.Decider),
		Answered: credentials.Answered(changes),
		Lock:     config.Queue.LockStation,
		Timeout:  ocppcore.ResponseTimeout,
		Now:      nil,
	})

	server.Engines = map[string]link.Engine{
		session.Subprotocol: engine16{
			runner: runner,
			store:  config.Store16,
			logger: config.Logger,
		},
	}

	return &core{
		link:   server,
		caller: credentials.NewCaller(runner, changes),
		admin: admin.NewServer(config.Stations, adminLink{
			Routes: config.Routes, server: server,
		}),
		events:  config.Events16,
		data:    config.Store16,
		health:  health.NewServer(),
		stopped: make(chan struct{}),
		logger:  config.Logger,
	}
}

// register adds the API services of the core to server: the Administration
// service, the OCPP 1.6 Command, Data and Events services and the gRPC
// health service.
func (c *core) register(server *grpc.Server) {
	adminpb.RegisterAdministrationServiceServer(server, c.admin)
	commandpb.RegisterCommandServiceServer(
		server, command.NewServer(caller16{sender: c.caller}),
	)
	datapb.RegisterDataServiceServer(server, data.NewServer(c.data))
	eventspb.RegisterEventsServiceServer(server, events.NewServer(
		openLog{Log: c.events, stopped: c.stopped},
	))
	healthpb.RegisterHealthServer(server, c.health)
}

// serve takes the gateway messages and checks the gateway nodes until ctx
// ends. It reports the core as serving to the health service while it
// runs. It ends every event stream when it returns. Call it once.
func (c *core) serve(ctx context.Context) error {
	defer close(c.stopped)

	failed := make(chan error, receivers)

	for range receivers {
		go func() { failed <- c.link.Run(ctx, c.report) }()
	}

	c.health.Resume()

	defer c.health.Shutdown()

	ticker := time.NewTicker(nodeCheckInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-failed:
			return c.linkEnded(ctx, err)
		case <-ticker.C:
			c.checkNodes(ctx)
		}
	}
}

// linkEnded returns the error of a receiver that stopped, or nil when it
// stopped because ctx ended.
func (*core) linkEnded(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return nil //nolint:nilerr // a stop, not a fault
	}

	return fmt.Errorf("gateway link: %w", err)
}

// checkNodes ends the connections of gateway nodes that stopped beating
// or restarted, and logs a failure.
func (c *core) checkNodes(ctx context.Context) {
	err := c.link.CheckNodes(ctx)
	if err != nil {
		c.logger.WarnContext(ctx, "check gateway nodes",
			slog.Any(errorKey, err))
	}
}

// report logs a gateway message whose handling failed.
func (c *core) report(msg queue.Message, err error) {
	c.logger.Warn("gateway message",
		slog.String("station_id", msg.StationID),
		slog.String("gateway_id", msg.Node),
		slog.Any(errorKey, err),
	)
}

// handle16 answers the CALLs of OCPP 1.6 Charge Points. Each frame gets a
// Dispatcher whose clock is the frame's time of receipt, so a Heartbeat
// answer and a StatusNotification carry the time the gateway took the
// frame.
func handle16(
	store dispatch.Store,
	decide decider.Decider,
) session.HandleFunc {
	return func(
		ctx context.Context,
		chargePoint chargepoint.Identity,
		call ocpp16j.Call,
		receivedAt time.Time,
	) (ocpp16j.Message, error) {
		dispatcher := dispatch.New(dispatch.Config{
			Store:   store,
			Decider: decide,
			Now:     func() time.Time { return receivedAt },
		})

		return dispatcher.HandleCall(ctx, chargePoint, call)
	}
}

// engine16 is the OCPP 1.6 engine of the gateway link.
type engine16 struct {
	runner *session.Runner
	store  store16
	logger *slog.Logger
}

// Open starts the session, then saves the event of the new connection.
func (e engine16) Open(ctx context.Context, conn link.Conn) error {
	err := e.runner.Open(ctx, connection(conn))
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
	err := e.runner.Frame(ctx, connection(conn), frame.Data, frame.ReceivedAt)
	if errors.Is(err, session.ErrMalformed) {
		e.logger.WarnContext(ctx, "malformed frame dropped",
			slog.String("station_id", conn.StationID),
			slog.Any(errorKey, err),
		)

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
	err := e.runner.Closed(ctx, connection(conn))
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

// errStopping ends the event streams of a core that stops.
var errStopping = errors.New("the core stops")

// openLog is an event log that fails once stopped is closed. An event stream
// has no end of its own, so the API server would wait for it on a stop.
type openLog struct {
	events.Log

	stopped <-chan struct{}
}

// After implements events.Log.
func (l openLog) After(
	ctx context.Context,
	eventId string,
	limit int,
) ([]*eventspb.Event, error) {
	select {
	case <-l.stopped:
		return nil, errStopping
	default:
		//nolint:wrapcheck // the log names its faults.
		return l.Log.After(ctx, eventId, limit)
	}
}

// connection returns the session connection of a link connection.
func connection(conn link.Conn) session.Connection {
	return session.Connection{
		Identity:     conn.StationID,
		ConnectionId: conn.ConnectionID,
	}
}

// linkSender writes the frames of the sessions through the gateway link.
type linkSender struct {
	server *link.Server
}

// Send sends frame to the connection, or fails with session.ErrOffline
// when the connection is no longer the station's open one.
func (s linkSender) Send(
	ctx context.Context,
	conn session.Connection,
	frame []byte,
) error {
	route, err := s.server.Route(ctx, conn.Identity)
	if err == nil && route.ConnectionID != conn.ConnectionId {
		err = link.ErrOffline
	}

	if err == nil {
		err = s.server.Send(ctx, route, frame)
	}

	if errors.Is(err, link.ErrOffline) {
		return fmt.Errorf(wrapRunner, session.ErrOffline, err)
	}

	//nolint:wrapcheck // the link names its faults.
	return err
}

// caller16 is the Caller of the Command service: it sends each command
// through the station's session.
type caller16 struct {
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
	answer, err := c.sender.Call(ctx, chargePoint, call)

	switch {
	case errors.Is(err, session.ErrOffline):
		return nil, fmt.Errorf(wrapRunner, command.ErrNotConnected, err)
	case errors.Is(err, credentials.ErrInvalidValue):
		return nil, fmt.Errorf(wrapRunner, command.ErrInvalidCall, err)
	case errors.Is(err, session.ErrNoAnswer):
		return nil, fmt.Errorf(wrapRunner, command.ErrNoAnswer, err)
	case err != nil:
		return nil, fmt.Errorf("command: %w", err)
	default:
		return answer, nil
	}
}
