package link

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/evcorehq/ocpp-gateway/queue"
	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/ocppapi/gateway"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/protobuf/proto"
)

// NodeTimeout is how long a gateway node may go without a heartbeat before
// the core takes it for gone: three missed beats of 10 seconds
// (docs/adr/0030 section 5).
const NodeTimeout = 30 * time.Second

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
// one to the [Server] of its operator (docs/adr/0040). Set Queue and Operators
// before the first call.
type Hub struct {
	// Queue is the core end of the queue port that carries the gateway
	// contract.
	Queue queue.Core
	// Operators finds the server of each operator.
	Operators Operators
	// Now returns the current time. Nil means time.Now.
	Now func() time.Time
	// Telemetry records the traces and metrics of the messages. Nil: none.
	Telemetry *Telemetry
}

// Run takes the gateway messages from the queue and handles each one with
// [Hub.Handle], until ctx ends or the queue fails.
//
// Run acknowledges a message once it is handled, and also a message that
// breaks the gateway contract, which no retry can fix. It releases a
// message whose handling failed otherwise, so the queue delivers it again
// before any later message of the station. It passes every such error to
// report, with the message and the context of its trace, and goes on. report
// may be nil.
//
// Run returns the error of the queue, or the error of ctx.
func (h *Hub) Run(
	ctx context.Context,
	report func(context.Context, queue.Message, error),
) error {
	for {
		delivery, err := h.receive(ctx)
		if err != nil {
			return err
		}

		h.take(ctx, delivery, report)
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
	nodes, err := h.Queue.Nodes(ctx)
	if err != nil {
		return fmt.Errorf("link: nodes: %w", err)
	}

	var errs []error

	for _, node := range nodes {
		errs = append(errs, h.checkNode(ctx, node))
	}

	return errors.Join(errs...)
}

func (h *Hub) checkNode(ctx context.Context, node queue.Node) error {
	gone := node.Age >= NodeTimeout
	boot := strings.ToLower(node.Boot)

	err := h.endNode(ctx, node.ID, func(conn Conn) bool {
		return gone || strings.ToLower(conn.ConnectionID) < boot
	})
	if err != nil || !gone {
		return err
	}

	err = h.Queue.Forget(ctx, node.ID)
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
//nolint:ireturn // The port hands out a queue.Delivery.
func (h *Hub) receive(ctx context.Context) (queue.Delivery, error) {
	err := ctx.Err()
	if err != nil {
		return nil, fmt.Errorf(wrapLink, err)
	}

	delivery, err := h.Queue.Receive(ctx)
	if err != nil {
		return nil, fmt.Errorf("link: receive: %w", err)
	}

	return delivery, nil
}

// take settles one delivery in the trace that its message carries, and
// passes the error to report.
func (h *Hub) take(
	ctx context.Context,
	delivery queue.Delivery,
	report func(context.Context, queue.Message, error),
) {
	var msg gateway.GatewayMessage

	err := proto.Unmarshal(delivery.Message().Body, &msg)
	if err != nil {
		err = fmt.Errorf("%w: %w", ErrBadMessage, err)
	}

	telemetry := h.telemetry()
	telemetry.waited(ctx, &msg, now(h.Now))

	ctx, span := telemetry.start(ctx, &msg)

	err = h.settle(ctx, delivery, &msg, err)
	if err != nil && report != nil {
		report(ctx, delivery.Message(), err)
	}

	finish(span, err)
}

// settle handles msg, the message of delivery, and acknowledges or releases
// the delivery. err tells that msg could not be decoded.
func (h *Hub) settle(
	ctx context.Context,
	delivery queue.Delivery,
	msg *gateway.GatewayMessage,
	err error,
) error {
	if err == nil {
		err = h.Handle(ctx, msg)
	}

	if err != nil && !errors.Is(err, ErrBadMessage) {
		return errors.Join(err, delivery.Release(ctx))
	}

	ackErr := delivery.Ack(ctx)
	if ackErr != nil {
		ackErr = fmt.Errorf("link: ack: %w", ackErr)
	}

	return errors.Join(err, ackErr)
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
	return cmp.Or(msg.GetOperatorSlug(), queue.DefaultOperator)
}

// connOf returns the connection that msg is about.
func connOf(msg *gateway.GatewayMessage) Conn {
	return Conn{
		StationID:    msg.GetStationId(),
		ConnectionID: msg.GetConnectionId(),
		GatewayID:    msg.GetGatewayId(),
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
