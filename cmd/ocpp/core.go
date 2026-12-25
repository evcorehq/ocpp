package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/evcorehq/ocpp-gateway/queue"
	"github.com/evcorehq/ocpp/admin"
	"github.com/evcorehq/ocpp/apiserver"
	"github.com/evcorehq/ocpp/link"
	"github.com/evcorehq/ocpp/registry"
	session16 "github.com/evcorehq/ocpp16/session"
	session201 "github.com/evcorehq/ocpp201/session"
	session21 "github.com/evcorehq/ocpp21/session"
	adminpb "github.com/evcorehq/ocppapi/admin"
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
// contract, a version engine for each OCPP version behind it, and the API
// services.
type core struct {
	link    *link.Server
	record  apiserver.Telemetry
	admin   *admin.Server
	ocpp16  *services16
	ocpp201 *services201
	ocpp21  *services21
	health  *health.Server
	// stopped is closed when serve ends, and ends the event streams.
	stopped chan struct{}
	logger  *slog.Logger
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
	// OCPP16 holds the ports of the OCPP 1.6 engine.
	OCPP16 config16
	// OCPP201 holds the ports of the OCPP 2.0.1 engine.
	OCPP201 config201
	// OCPP21 holds the ports of the OCPP 2.1 engine.
	OCPP21 config21
	// Logger takes the faults that no caller sees.
	Logger *slog.Logger
	// Record takes the traces and metrics.
	Record apiserver.Telemetry
}

// newCore composes the core on the stores of config.
func newCore(config coreConfig) *core {
	server := &link.Server{
		Queue:    config.Queue,
		Registry: config.Stations,
		Routes:   config.Routes,
		Engines:  nil,
		Now:      nil,
		Telemetry: link.NewTelemetry(
			config.Record.Tracers, config.Record.Meters,
		),
	}

	services := &core{
		link:   server,
		record: config.Record,
		admin: admin.NewServer(config.Stations, adminLink{
			Routes: config.Routes, server: server,
		}),
		ocpp16:  newServices16(config, server),
		ocpp201: newServices201(config, server),
		ocpp21:  newServices21(config, server),
		health:  health.NewServer(),
		stopped: make(chan struct{}),
		logger:  config.Logger,
	}

	server.Engines = map[string]link.Engine{
		session16.Subprotocol:  namedEngine{services.ocpp16.engine},
		session201.Subprotocol: namedEngine{services.ocpp201.engine},
		session21.Subprotocol:  namedEngine{services.ocpp21.engine},
	}

	return services
}

// register adds the API services of the core to server: the Administration
// service, the Command, Data and Events services of each OCPP version and
// the gRPC health service.
func (c *core) register(server *grpc.Server) {
	adminpb.RegisterAdministrationServiceServer(server, c.admin)
	c.ocpp16.register(server, c.stopped)
	c.ocpp201.register(server, c.stopped)
	c.ocpp21.register(server, c.stopped)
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
	const name = "check gateway nodes"

	_ = background(ctx, c.record.Tracers, name,
		func(ctx context.Context) error {
			err := c.link.CheckNodes(ctx)
			if err != nil {
				c.logger.WarnContext(ctx, name, slog.Any(errorKey, err))
			}

			return err //nolint:wrapcheck // Logged here.
		},
	)
}

// report logs a gateway message whose handling failed.
func (c *core) report(ctx context.Context, msg queue.Message, err error) {
	c.logger.WarnContext(ctx, "gateway message",
		slog.String(stationKey, msg.StationID),
		slog.String(gatewayKey, msg.Node),
		slog.Any(errorKey, err),
	)
}

// errStopping ends the event streams of a core that stops.
var errStopping = errors.New("the core stops")

// eventLog reads the events of one OCPP version. E is the Event message of
// its Events API.
type eventLog[E any] interface {
	After(ctx context.Context, eventId string, limit int) ([]E, error)
}

// openLog is an event log that fails once stopped is closed. An event stream
// has no end of its own, so the API server would wait for it on a stop.
type openLog[E any] struct {
	log     eventLog[E]
	stopped <-chan struct{}
}

// After implements events.Log of each OCPP version.
func (l openLog[E]) After(
	ctx context.Context,
	eventId string,
	limit int,
) ([]E, error) {
	select {
	case <-l.stopped:
		return nil, errStopping
	default:
		//nolint:wrapcheck // the log names its faults.
		return l.log.After(ctx, eventId, limit)
	}
}

// sendFrame sends frame to the connection. It fails with link.ErrOffline when
// the connection is no longer the station's open one.
func sendFrame(
	ctx context.Context,
	server *link.Server,
	stationID, connectionID string,
	frame []byte,
) error {
	route, err := server.Route(ctx, stationID)
	if err == nil && route.ConnectionID != connectionID {
		err = link.ErrOffline
	}

	if err == nil {
		err = server.Send(ctx, route, frame)
	}

	//nolint:wrapcheck // the link names its faults.
	return err
}
