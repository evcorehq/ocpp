package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/evcorehq/ocpp-gateway/queue"
	"github.com/evcorehq/ocpp/apiserver"
	"github.com/evcorehq/ocpp/link"
	"github.com/evcorehq/ocpp/operator"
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

// core is the composed core program: the core side of the gateway contract,
// and the engines and API services of each operator behind it.
type core struct {
	link      *link.Hub
	operators *operatorCores
	record    apiserver.Telemetry
	health    *health.Server
	// stopped is closed when serve ends, and ends the event streams.
	stopped chan struct{}
	logger  *slog.Logger
}

// coreConfig holds what newCore composes.
type coreConfig struct {
	// Queue is the core end of the queue port.
	Queue queue.Core
	// Operators keeps the operators.
	Operators operator.Store
	// OnNode returns the slugs of the operators with an open connection on a
	// gateway node.
	OnNode func(ctx context.Context, gatewayID string) ([]string, error)
	// Stores returns the stores of the operator with the id.
	Stores func(operatorID string) stores
	// Dial connects to the Decider of an operator.
	Dial dialFunc
	// Logger takes the faults that no caller sees.
	Logger *slog.Logger
	// Record takes the traces and metrics.
	Record apiserver.Telemetry
}

// newCore composes the core on the stores of config.
func newCore(config coreConfig) *core {
	stopped := make(chan struct{})
	operators := &operatorCores{
		cores:   map[string]*operatorCore{},
		stopped: stopped,
		config:  config,
		mu:      sync.Mutex{},
	}

	return &core{
		link: &link.Hub{
			Queue:     config.Queue,
			Operators: operators,
			Now:       nil,
			Telemetry: link.NewTelemetry(
				config.Record.Tracers, config.Record.Meters,
			),
		},
		operators: operators,
		record:    config.Record,
		health:    health.NewServer(),
		stopped:   stopped,
		logger:    config.Logger,
	}
}

// setDefault gives the default operator its API token and its Decider, which
// are settings of the program.
func (c *core) setDefault(
	ctx context.Context,
	token, deciderAddress string,
) error {
	kept := c.operators.config.Operators

	err := kept.SetToken(ctx, operator.DefaultID, operator.HashToken(token))
	if err != nil {
		return err //nolint:wrapcheck // the store names its faults.
	}

	_, err = kept.SetDecider(ctx, operator.DefaultID, deciderAddress)

	return err //nolint:wrapcheck // the store names its faults.
}

// services returns every service of the APIs: those of the default operator,
// which has them all, and the gRPC health service.
func (c *core) services(ctx context.Context) (*apiserver.Services, error) {
	found, err := c.operators.config.Operators.Operator(
		ctx, operator.DefaultID,
	)
	if err != nil {
		return nil, err //nolint:wrapcheck // the store names its faults.
	}

	composed, err := c.operators.core(found)
	if err != nil {
		return nil, err
	}

	healthpb.RegisterHealthServer(composed.services, c.health)

	return composed.services, nil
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
	// The queue names a station by its operator and its identity.
	slug, stationID, _ := strings.Cut(msg.StationID, "/")

	c.logger.WarnContext(ctx, "gateway message",
		slog.String(operatorKey, slug),
		slog.String(stationKey, stationID),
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
