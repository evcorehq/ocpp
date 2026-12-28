package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/evcorehq/ocpp/apiserver"
	"github.com/evcorehq/ocpp/link"
	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/ocppqueue"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

// nodeCheckInterval is how often the core looks for gateway nodes that
// stopped beating or restarted. A node beats every 10 seconds (ADR 0030
// section 5).
const nodeCheckInterval = 10 * time.Second

// receivers is how many receivers take messages from the queue at once. The
// queue keeps the order of each station across receivers.
//
// Known bound: a receiver holds its message while the Decider answers. So when
// this many stations wait on the Decider, the other stations and the commands
// of this instance wait for up to the Decider deadline.
const receivers = 32

// repliers is how many receivers take the replies to this instance.
const repliers = 1

// errorKey is the log key of an error.
const errorKey = "error"

// wrapRunner is the error format of the session runner adapters.
const wrapRunner = "%w: %w"

// wrapCommand is the error format of a command.
const wrapCommand = "command: %w"

// core is the composed core program: the core side of the gateway contract,
// and the engines and API services of each operator behind it.
type core struct {
	link      *link.Hub
	replies   *link.Replies
	operators *operatorCores
	record    apiserver.Telemetry
	health    *health.Server
	// stopped is closed when serve ends, and ends the event streams.
	stopped chan struct{}
	logger  *slog.Logger
}

// coreConfig holds what newCore composes.
type coreConfig struct {
	// Queue carries the messages between the gateway nodes and the core, and
	// between the instances of the core.
	Queue ocppqueue.Queue
	// Nodes keeps the heartbeats of the gateway nodes.
	Nodes link.Nodes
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
	replies := link.NewReplies(config.Queue)
	operators := &operatorCores{
		cores:   map[string]*operatorCore{},
		replies: replies,
		stopped: stopped,
		config:  config,
		mu:      sync.Mutex{},
	}

	return &core{
		link: &link.Hub{
			Queue:     config.Queue,
			Nodes:     config.Nodes,
			Operators: operators,
			Now:       nil,
			Telemetry: link.NewTelemetry(
				config.Record.Tracers, config.Record.Meters,
			),
		},
		replies:   replies,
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

// serve takes the messages from the queue and checks the gateway nodes until
// ctx ends. It reports the core as serving to the health service while it
// runs. It ends every event stream when it returns. Call it once.
func (c *core) serve(ctx context.Context) error {
	defer close(c.stopped)

	failed := make(chan error, receivers+repliers)

	go func() { failed <- c.replies.Run(ctx) }()

	for range receivers {
		go func() { failed <- c.link.Run(ctx, c.report) }()
	}

	c.health.Resume()

	defer c.health.Shutdown()

	watching, stop := context.WithCancel(ctx)
	defer stop()

	go c.watchNodes(watching)

	select {
	case <-ctx.Done():
		return nil
	case err := <-failed:
		return c.linkEnded(ctx, err)
	}
}

// watchNodes checks the gateway nodes until ctx ends.
//
// The first check waits until a node that runs has sent a heartbeat again. The
// ones that came while no core ran are still in the queue, so an old one says
// nothing yet.
func (c *core) watchNodes(ctx context.Context) {
	wait := link.NodeTimeout

	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
			c.checkNodes(ctx)

			wait = nodeCheckInterval
		}
	}
}

// linkEnded returns the error of a receiver that stopped, or nil when it
// stopped because ctx ended.
func (*core) linkEnded(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return nil //nolint:nilerr // a stop, not a fault
	}

	return fmt.Errorf("queue: %w", err)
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

// report logs a message of the queue whose handling failed.
func (c *core) report(ctx context.Context, failure link.Failure) {
	c.logger.WarnContext(ctx, "queue message",
		slog.String(operatorKey, failure.Operator),
		slog.String(stationKey, failure.Conn.StationID),
		slog.String(gatewayKey, failure.Conn.GatewayID),
		slog.Any(errorKey, failure.Err),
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
