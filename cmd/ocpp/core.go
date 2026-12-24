package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/evcorehq/ocpp-gateway/queue"
	"github.com/evcorehq/ocpp/link"
	"github.com/evcorehq/ocpp/registry"
	"github.com/evcorehq/ocpp16/chargepoint"
	"github.com/evcorehq/ocpp16/decider"
	"github.com/evcorehq/ocpp16/dispatch"
	"github.com/evcorehq/ocpp16/grpc/command"
	"github.com/evcorehq/ocpp16/memstore"
	"github.com/evcorehq/ocpp16/session"
	"github.com/evcorehq/ocpp16j"
	commandpb "github.com/evcorehq/ocppapi/ocpp16/command"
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
	link   *link.Server
	runner *session.Runner
	health *health.Server
	logger *slog.Logger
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
	// Decider gives the business answers of the CSMS. Nil: the spec
	// fallback answers (ADR 0017).
	Decider decider.Decider
	// Logger takes the faults that no caller sees.
	Logger *slog.Logger
}

// newCore composes the core on the stores of config.
//
// Known limit: the OCPP 1.6 aggregates, such as the transactions, still
// live in memory. Their PostgreSQL store comes next.
func newCore(config coreConfig) *core {
	server := &link.Server{
		Queue:        config.Queue,
		Registry:     config.Stations,
		Routes:       config.Routes,
		Engines:      nil,
		Now:          nil,
		AdmitUnknown: true,
	}

	runner := session.New(session.Config{
		Store:   config.Sessions,
		Sender:  linkSender{server: server},
		Handle:  handle16(memstore.New(), config.Decider),
		Lock:    config.Queue.LockStation,
		Timeout: ocppcore.ResponseTimeout,
		Now:     nil,
	})

	server.Engines = map[string]link.Engine{
		session.Subprotocol: engine16{runner: runner, logger: config.Logger},
	}

	return &core{
		link:   server,
		runner: runner,
		health: health.NewServer(),
		logger: config.Logger,
	}
}

// register adds the API services of the core to server: the OCPP 1.6
// Command service and the gRPC health service.
func (c *core) register(server *grpc.Server) {
	commandpb.RegisterCommandServiceServer(
		server, command.NewServer(caller16{runner: c.runner}),
	)
	healthpb.RegisterHealthServer(server, c.health)
}

// serve takes the gateway messages and checks the gateway nodes until ctx
// ends. It reports the core as serving to the health service while it
// runs.
func (c *core) serve(ctx context.Context) error {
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
	logger *slog.Logger
}

func (e engine16) Open(ctx context.Context, conn link.Conn) error {
	//nolint:wrapcheck // Runner names its faults.
	return e.runner.Open(ctx, connection(conn))
}

// Frame passes a frame to the session. A frame that is not OCPP-J is
// logged and dropped: its CALLERROR needs an addition to ocpp16j first.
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

func (e engine16) Closed(ctx context.Context, conn link.Conn) error {
	//nolint:wrapcheck // Runner names its faults.
	return e.runner.Closed(ctx, connection(conn))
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
	runner *session.Runner
}

// Call maps the errors of the session to the ones of the Command
// service: no open connection gives command.ErrNotConnected (Unavailable),
// no answer in time gives command.ErrNoAnswer (DeadlineExceeded). The
// error of ctx passes as it is.
//
//nolint:ireturn // The answer is a CallResult or a CallError.
func (c caller16) Call(
	ctx context.Context,
	chargePoint chargepoint.Identity,
	call ocpp16j.Call,
) (ocpp16j.Message, error) {
	answer, err := c.runner.Call(ctx, chargePoint, call)

	switch {
	case errors.Is(err, session.ErrOffline):
		return nil, fmt.Errorf(wrapRunner, command.ErrNotConnected, err)
	case errors.Is(err, session.ErrNoAnswer):
		return nil, fmt.Errorf(wrapRunner, command.ErrNoAnswer, err)
	case err != nil:
		return nil, fmt.Errorf("command: %w", err)
	default:
		return answer, nil
	}
}
