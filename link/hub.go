package link

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/ocppapi/gateway"
	"github.com/evcorehq/ocppqueue"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/protobuf/proto"
)

// NodeTimeout is how long a gateway node may go without a heartbeat before
// the core takes it for gone: three missed beats of 10 seconds
// (docs/adr/0030 section 5).
const NodeTimeout = 30 * time.Second

// nodesTimeout is the most time for one read of the node table.
const nodesTimeout = 2 * time.Second

// wrapKind wraps an error, and the one that says what to do with it.
const wrapKind = "%w: %w"

// Operators finds the operators that a [Hub] serves. An implementation is
// safe for concurrent use.
type Operators interface {
	// Server returns the server of the operator with the slug, or an error
	// that wraps operator.ErrUnknown when there is no such operator.
	Server(ctx context.Context, slug string) (*Server, error)
	// OnNode returns the slugs of the operators with a station that has an
	// open connection on the gateway node.
	OnNode(ctx context.Context, gatewayID string) ([]string, error)
}

// Hub takes the messages of all gateway nodes from the queue and gives each
// one to the [Server] of its operator (docs/adr/0040). Set Queue, Nodes and
// Operators before the first call.
type Hub struct {
	// Queue carries the gateway contract. Its messages for the core are on
	// [gateway.CoreDestination].
	Queue ocppqueue.Queue
	// Nodes keeps the heartbeats of the gateway nodes.
	Nodes Nodes
	// Operators finds the server of each operator.
	Operators Operators
	// Now returns the current time. Nil means time.Now.
	Now func() time.Time
	// Telemetry records the traces and metrics of the messages. Nil: none.
	Telemetry *Telemetry
}

// Failure is a message whose handling failed.
type Failure struct {
	// Err is the error.
	Err error
	// Operator is the slug of the operator of the station.
	Operator string
	// Conn is the connection of the message. It has only the station for work
	// of the core, and only the gateway node for a heartbeat.
	Conn Conn
}

// Run takes the messages for the core from the queue and handles each one,
// until ctx ends or the queue fails. A gateway message goes to [Hub.Handle],
// a heartbeat to the Nodes, and the work of a core instance ([Server.Post])
// to the server of its operator.
//
// Run acknowledges a message once it is handled, and also a message that
// breaks the gateway contract, which no retry can fix. Before that, it tells
// the gateway node that a Frame is handled. It releases a message whose
// handling failed otherwise, so the queue delivers it again before any later
// message of the station. Before the release it waits, longer after each
// failure in a row, up to 5 seconds. It passes every such error to report,
// with the context of its trace, and goes on. report may be nil.
//
// When ctx ends, Run finishes the message that it handles, for no longer than
// 5 seconds, and returns. A message that is handled half can have its effect
// twice, such as a second transaction for one StartTransaction.req.
//
// Run returns the error of the queue, or the error of ctx.
func (h *Hub) Run(
	ctx context.Context,
	report func(context.Context, Failure),
) error {
	if report == nil {
		report = func(context.Context, Failure) {}
	}

	working, stop := outlive(ctx)
	defer stop()

	pause := firstPause

	for {
		delivery, err := h.receive(ctx)
		if err != nil {
			return err
		}

		if h.take(working, delivery, report) {
			pause = firstPause

			continue
		}

		rest(ctx, pause)

		pause = min(pause+pause, longestPause)

		release(working, delivery, report)
	}
}

// release gives the message back to the queue, which delivers it again.
func release(
	ctx context.Context,
	delivery ocppqueue.Delivery,
	report func(context.Context, Failure),
) {
	err := delivery.Release(ctx)
	if err != nil {
		report(ctx, Failure{
			Err:      fmt.Errorf("link: release: %w", err),
			Operator: "", Conn: noConn(),
		})
	}
}

// The waits before a message whose handling failed comes again.
const (
	firstPause   = 50 * time.Millisecond
	longestPause = 5 * time.Second
)

// finishTimeout is how long the message in work may take after ctx of
// [Hub.Run] ended.
const finishTimeout = 5 * time.Second

// outlive returns a context that ends finishTimeout after ctx, and a function
// that ends it at once.
func outlive(ctx context.Context) (context.Context, context.CancelFunc) {
	working, cancel := context.WithCancel(context.WithoutCancel(ctx))
	stop := context.AfterFunc(ctx, func() {
		rest(working, finishTimeout)
		cancel()
	})

	return working, func() {
		stop()
		cancel()
	}
}

// rest returns after pause, or when ctx ends.
func rest(ctx context.Context, pause time.Duration) {
	timer := time.NewTimer(pause)
	defer timer.Stop()

	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}

// noConn returns the connection of a failure that has none.
func noConn() Conn {
	return Conn{
		StationID: "", ConnectionID: "", GatewayID: "", BootID: "",
		Subprotocol: "",
	}
}

// Handle gives msg to the server of its operator, as [Server.Handle] does. A
// message without an operator is for the default one.
//
// It refuses a station of an operator that does not exist with HTTP 404, as
// an unknown station (OCPP-J 1.6 section 3.2).
func (h *Hub) Handle(ctx context.Context, msg *gateway.GatewayMessage) error {
	server, err := h.Operators.Server(ctx, slugOf(msg))
	if errors.Is(err, operator.ErrUnknown) {
		return h.refuse(ctx, msg)
	}

	if err != nil {
		return fmt.Errorf(wrapLink, err)
	}

	return server.Handle(ctx, msg)
}

// CheckNodes applies the gateway node heartbeats (docs/adr/0030 section
// 5). A node with no heartbeat for [NodeTimeout] is gone: the hub ends
// all its connections and forgets the node. A node that restarted beats
// with a new boot id: the hub ends its connections that are older than
// that boot id, since their sockets are gone. Connection ids and boot ids
// are UUIDs of version 7 made by the node, so their text order is their
// time order and the check needs no state.
//
// The core calls it at the heartbeat interval. A second call changes
// nothing.
func (h *Hub) CheckNodes(ctx context.Context) error {
	nodes, err := h.listNodes(ctx)
	if err != nil {
		return err
	}

	var errs []error

	for _, node := range nodes {
		errs = append(errs, h.endGone(ctx, node))
	}

	return errors.Join(errs...)
}

// ReadNodes reports whether the node table answers in time. After an error of
// CheckNodes no heartbeat may have been stored for a while, so the ages say
// nothing until each node could beat again: wait until ReadNodes returns nil,
// then [NodeTimeout], and only then call CheckNodes.
func (h *Hub) ReadNodes(ctx context.Context) error {
	_, err := h.listNodes(ctx)

	return err
}

// listNodes returns the nodes. It does not wait for a table that hangs: the
// heartbeats wait then too, so the ages that it would give are too high.
func (h *Hub) listNodes(ctx context.Context) ([]Node, error) {
	ctx, stop := context.WithTimeout(ctx, nodesTimeout)
	defer stop()

	nodes, err := h.Nodes.Nodes(ctx)
	if err != nil {
		return nil, fmt.Errorf("link: nodes: %w", err)
	}

	return nodes, nil
}

// endGone ends the connections of node that are gone.
func (h *Hub) endGone(ctx context.Context, node Node) error {
	gone := node.Age >= NodeTimeout
	boot := strings.ToLower(node.BootID)

	err := h.endNode(ctx, node.ID, func(conn Conn) bool {
		return gone || strings.ToLower(conn.ConnectionID) < boot
	})
	if err != nil || !gone {
		return err
	}

	err = h.Nodes.Forget(ctx, node)
	if err != nil {
		return fmt.Errorf("link: forget: %w", err)
	}

	return nil
}

// endNode ends every connection of the gateway node for which stale is true,
// for each operator.
func (h *Hub) endNode(
	ctx context.Context,
	gatewayID string,
	stale func(Conn) bool,
) error {
	slugs, err := h.Operators.OnNode(ctx, gatewayID)
	if err != nil {
		return fmt.Errorf(wrapLink, err)
	}

	var errs []error

	for _, slug := range slugs {
		server, err := h.Operators.Server(ctx, slug)
		if err != nil {
			errs = append(errs, fmt.Errorf(wrapLink, err))

			continue
		}

		errs = append(errs, server.endNode(ctx, gatewayID, stale))
	}

	return errors.Join(errs...)
}

// receive returns the next delivery. It checks ctx first: a backend can
// hand out a waiting message even after ctx ended, and a released message
// comes back at once.
//
//nolint:ireturn // The port hands out an ocppqueue.Delivery.
func (h *Hub) receive(ctx context.Context) (ocppqueue.Delivery, error) {
	err := ctx.Err()
	if err != nil {
		return nil, fmt.Errorf(wrapLink, err)
	}

	delivery, err := h.Queue.Receive(ctx, gateway.CoreDestination)
	if err != nil {
		return nil, fmt.Errorf("link: receive: %w", err)
	}

	return delivery, nil
}

// take handles one delivery, and reports a failure. It acknowledges the
// message and returns true, or it returns false when the message must come
// again.
func (h *Hub) take(
	ctx context.Context,
	delivery ocppqueue.Delivery,
	report func(context.Context, Failure),
) bool {
	var input gateway.CoreInput

	err := proto.Unmarshal(delivery.Message().Body, &input)
	if err != nil {
		return drop(
			ctx, delivery, fmt.Errorf(wrapKind, ErrBadMessage, err), report,
		)
	}

	switch body := input.GetBody().(type) {
	case *gateway.CoreInput_GatewayMessage:
		return h.takeMessage(ctx, delivery, body.GatewayMessage, report)
	case *gateway.CoreInput_NodeHeartbeat:
		return h.takeBeat(ctx, delivery, body.NodeHeartbeat, report)
	case *gateway.CoreInput_CoreMessage:
		return h.takeWork(ctx, delivery, body.CoreMessage, report)
	default:
		return drop(ctx, delivery, errNoBody, report)
	}
}

// drop is take for a message that nobody can read.
func drop(
	ctx context.Context,
	delivery ocppqueue.Delivery,
	reason error,
	report func(context.Context, Failure),
) bool {
	done, err := settle(ctx, delivery, reason)
	report(ctx, Failure{Err: err, Operator: "", Conn: noConn()})

	return done
}

// takeMessage handles a gateway message in the trace that it carries.
func (h *Hub) takeMessage(
	ctx context.Context,
	delivery ocppqueue.Delivery,
	msg *gateway.GatewayMessage,
	report func(context.Context, Failure),
) bool {
	telemetry := h.telemetry()
	telemetry.waited(ctx, msg, now(h.Now))

	ctx, span := telemetry.start(ctx, msg)

	err := h.Handle(ctx, msg)
	if err == nil {
		err = h.handled(ctx, msg)
	}

	done, err := settle(ctx, delivery, err)
	if err != nil {
		report(ctx, Failure{
			Err: err, Operator: slugOf(msg), Conn: connOf(msg),
		})
	}

	finish(span, err)

	return done
}

// handled tells the gateway node that the core is done with a Frame, so the
// node counts it no longer (docs/adr/0030 section 2).
func (h *Hub) handled(ctx context.Context, msg *gateway.GatewayMessage) error {
	frame := msg.GetFrame()
	if frame == nil {
		return nil
	}

	return publish(
		ctx, h.Queue, slugOf(msg), connOf(msg), frameHandled(frame),
	)
}

// takeBeat stores the heartbeat of a gateway node.
func (h *Hub) takeBeat(
	ctx context.Context,
	delivery ocppqueue.Delivery,
	heartbeat *gateway.NodeHeartbeat,
	report func(context.Context, Failure),
) bool {
	conn := noConn()
	conn.GatewayID = heartbeat.GetGatewayId()
	conn.BootID = heartbeat.GetBootId()

	err := checkNode(conn)
	if err == nil {
		err = h.Nodes.Beat(ctx, conn.GatewayID, conn.BootID)
	}

	done, err := settle(ctx, delivery, err)
	if err != nil {
		report(ctx, Failure{Err: err, Operator: "", Conn: conn})
	}

	return done
}

// takeWork does the work of a core instance, in the trace of its caller.
func (h *Hub) takeWork(
	ctx context.Context,
	delivery ocppqueue.Delivery,
	encoded []byte,
	report func(context.Context, Failure),
) bool {
	var task work

	err := json.Unmarshal(encoded, &task)
	if err != nil {
		err = fmt.Errorf(wrapKind, ErrBadMessage, err)
	}

	ctx, span := h.telemetry().startWork(ctx, task)

	reply := noAnswer

	if err == nil {
		reply, err = h.do(ctx, task)
	}

	done, err := settle(ctx, delivery, err)
	if done && !errors.Is(err, errAck) {
		err = errors.Join(err, reply(ctx))
	}

	if err != nil {
		conn := noConn()
		conn.StationID = task.StationID
		report(ctx, Failure{Err: err, Operator: task.Operator, Conn: conn})
	}

	finish(span, err)

	return done
}

// do gives the work to the server of its operator. An operator that is gone
// has no station that the work can be for.
func (h *Hub) do(ctx context.Context, task work) (answer, error) {
	server, err := h.Operators.Server(ctx, task.Operator)
	if errors.Is(err, operator.ErrUnknown) {
		return noAnswer, fmt.Errorf(wrapKind, errGivenUp, err)
	}

	if err != nil {
		return noAnswer, fmt.Errorf(wrapLink, err)
	}

	return server.do(ctx, task)
}

// errAck reports a message that was handled, and that can come again because
// its Ack failed.
var errAck = errors.New("link: ack")

// settle acknowledges a message that was handled with err, and returns true
// with every error. It returns false when the message must come again.
func settle(
	ctx context.Context,
	delivery ocppqueue.Delivery,
	err error,
) (bool, error) {
	if err != nil && !errors.Is(err, ErrBadMessage) &&
		!errors.Is(err, errGivenUp) {
		return false, err
	}

	ackErr := delivery.Ack(ctx)
	if ackErr != nil {
		ackErr = fmt.Errorf(wrapKind, errAck, ackErr)
	}

	return true, errors.Join(err, ackErr)
}

// refuse answers a message of a station whose operator does not exist. An
// operator without stations can be deleted, so an open connection comes only
// from a message that was late: its socket must close.
func (h *Hub) refuse(ctx context.Context, msg *gateway.GatewayMessage) error {
	conn := connOf(msg)

	err := checkEnvelope(conn)
	if err != nil {
		return err
	}

	switch msg.GetBody().(type) {
	case *gateway.GatewayMessage_Connect:
		trace.SpanFromContext(ctx).SetAttributes(
			refusedKey.Int64(statusNotFound),
		)

		return publish(
			ctx, h.Queue, slugOf(msg), conn, refused(statusNotFound),
		)
	case *gateway.GatewayMessage_Frame:
		return publish(
			ctx, h.Queue, slugOf(msg), conn,
			closeBody(closeNormal, reasonRemoved),
		)
	case *gateway.GatewayMessage_Closed:
		return nil
	default:
		return errNoBody
	}
}

// slugOf returns the slug of the operator that msg is for.
func slugOf(msg *gateway.GatewayMessage) string {
	return cmp.Or(msg.GetOperatorSlug(), gateway.DefaultOperator)
}

// connOf returns the connection that msg is about.
func connOf(msg *gateway.GatewayMessage) Conn {
	return Conn{
		StationID:    msg.GetStationId(),
		ConnectionID: msg.GetConnectionId(),
		GatewayID:    msg.GetGatewayId(),
		BootID:       msg.GetBootId(),
		Subprotocol:  msg.GetSubprotocol(),
	}
}

// now returns the time of clock, or of time.Now when clock is nil.
func now(clock func() time.Time) time.Time {
	if clock == nil {
		return time.Now()
	}

	return clock()
}
