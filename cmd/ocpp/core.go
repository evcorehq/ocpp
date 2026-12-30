package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/evcorehq/ocpp/apiserver"
	"github.com/evcorehq/ocpp/grpcapi/events"
	"github.com/evcorehq/ocpp/link"
	"github.com/evcorehq/ocpp/operator"
	eventspb "github.com/evcorehq/ocppapi/events"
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
// A receiver holds its message while the Decider answers. One operator can have
// maxDeciderCalls of them, so that its Decider stops no station of another
// operator, and no message that needs no Decider.
const receivers = 64

// queuePause is the wait before the core asks the queue server again after a
// fault. The driver has tried a few times before it reports one.
const queuePause = time.Second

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
	// endStreams ends the event streams, and endCommands the commands that
	// wait for a station.
	endStreams, endCommands context.CancelFunc
	logger                  *slog.Logger
}

// endings tells the API services of a core that stops when to end a request.
type endings struct {
	// streams is closed when the event streams must end.
	streams <-chan struct{}
	// commands is closed when no command may wait for its answer any longer.
	commands <-chan struct{}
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
	streams, endStreams := context.WithCancel(context.Background())
	waiting, endCommands := context.WithCancel(context.Background())
	replies := link.NewReplies(config.Queue)
	operators := &operatorCores{
		cores:   map[string]*operatorCore{},
		replies: replies,
		endings: endings{
			streams: streams.Done(), commands: waiting.Done(),
		},
		config: config,
		mu:     sync.Mutex{},
	}

	// The core serves once it takes messages.
	checks := health.NewServer()
	checks.Shutdown()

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
		replies:     replies,
		operators:   operators,
		record:      config.Record,
		health:      checks,
		endStreams:  endStreams,
		endCommands: endCommands,
		logger:      config.Logger,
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
// ctx ends. Then it finishes the messages in work and ends every event stream.
// It reports the core as serving to the health service while it runs. Call it
// once.
//
// When the queue server does not answer, serve tries again until it does. The
// APIs that need only the database go on.
func (c *core) serve(ctx context.Context) error {
	defer c.endStreams()
	defer c.health.Shutdown()

	c.health.Resume()

	watching, stop := context.WithCancel(ctx)
	defer stop()

	go c.watchNodes(watching)

	for {
		err := c.takeMessages(ctx)

		switch {
		case ctx.Err() != nil:
			return nil
		case errors.Is(err, ocppqueue.ErrClosed):
			return fmt.Errorf("queue: %w", err)
		default:
			c.logger.WarnContext(
				ctx, "the queue does not answer", slog.Any(errorKey, err),
			)
		}

		select {
		case <-ctx.Done():
		case <-time.After(queuePause):
		}
	}
}

// takeMessages runs the receivers until ctx ends or one of them fails, and
// returns the error of the first one. The messages in work are then finished.
func (c *core) takeMessages(ctx context.Context) error {
	ctx, stop := context.WithCancel(ctx)
	ended := make(chan error, receivers+repliers)

	go func() { ended <- c.replies.Run(ctx) }()

	for range receivers {
		go func() { ended <- c.link.Run(ctx, c.report) }()
	}

	err := <-ended

	stop()

	for range receivers + repliers - oneResult {
		err = cmp.Or(err, <-ended)
	}

	return err //nolint:wrapcheck // Run names its faults.
}

// beginStop ends what has no end of its own, before the open requests end: the
// event streams, and the traffic of a load balancer that asks for the health.
func (c *core) beginStop() {
	c.health.Shutdown()
	c.endStreams()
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

// openLog is an event log that fails once stopped is closed. An event stream
// has no end of its own, so the API server would wait for it on a stop.
type openLog struct {
	log     events.Log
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
		return l.log.After(ctx, eventId, limit)
	}
}
