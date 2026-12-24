package link

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/evcorehq/ocpp-gateway/queue"
	"github.com/evcorehq/ocpp/registry"
	"github.com/evcorehq/ocppapi/gateway"
	"google.golang.org/protobuf/proto"
)

// NodeTimeout is how long a gateway node may go without a heartbeat before
// the core takes it for gone: three missed beats of 10 seconds
// (docs/adr/0030 section 5).
const NodeTimeout = 30 * time.Second

// closeNormal is the WebSocket close code of a connection that a newer
// one of the same station replaced (RFC 6455 section 7.4.1,
// docs/adr/0013).
const closeNormal = 1000

// closeAbnormal is the WebSocket close code of a connection that ended
// without a close frame (RFC 6455 section 7.4.1).
const closeAbnormal = 1006

// noCloseCode is the code of a Closed message that sets none.
const noCloseCode = 0

// reasonNodeGone is the close reason of a connection whose gateway node
// stopped or restarted.
const reasonNodeGone = "gateway node gone"

// statusNotFound refuses a station that the registry does not know
// (OCPP-J 1.6 section 3.2).
const statusNotFound = 404

// noSecurityProfile is the security profile of a station that has not
// connected yet.
const noSecurityProfile = 0

// wrapLink wraps the error of a port.
const wrapLink = "link: %w"

// reasonReplaced is the close reason of a connection that a newer one of
// the same station replaced.
const reasonReplaced = "replaced by a newer connection"

// Errors of a gateway message that the server cannot apply. Each one
// wraps ErrBadMessage.
var (
	// ErrBadMessage reports a gateway message that breaks the gateway
	// contract. The server drops it.
	ErrBadMessage = errors.New("bad gateway message")

	errNoStationID    = fmt.Errorf("%w: no station id", ErrBadMessage)
	errNoConnectionID = fmt.Errorf("%w: no connection id", ErrBadMessage)
	errNoGatewayID    = fmt.Errorf("%w: no gateway id", ErrBadMessage)
	errNoBody         = fmt.Errorf("%w: no body", ErrBadMessage)
)

// Server is the core side of the gateway contract. Set every field before
// the first call; the zero value is not ready to use.
type Server struct {
	// Queue is the core end of the queue port that carries the gateway
	// contract.
	Queue queue.Core
	// Registry holds the stations the engine knows.
	Registry registry.Store
	// Routes keeps the open connection of each station.
	Routes Routes
	// Engines holds the version engine of each subprotocol the core
	// serves, keyed by subprotocol, for example "ocpp1.6".
	Engines map[string]Engine
	// Now returns the current time. The server uses it as the time of
	// receipt of a frame that carries none. Nil means time.Now.
	Now func() time.Time
	// AdmitUnknown makes the server accept a station that the registry
	// does not know, and add it to the registry. When false, the server
	// refuses such a station with HTTP 404 (OCPP-J 1.6 section 3.2).
	//
	// Proposal: the M1 core sets it, because the Administration API that
	// adds stations comes in M2.
	AdmitUnknown bool
}

// Run takes the gateway messages from the queue and handles each one with
// [Server.Handle], until ctx ends or the queue fails.
//
// Run acknowledges a message once it is handled, and also a message that
// breaks the gateway contract, which no retry can fix. It releases a
// message whose handling failed otherwise, so the queue delivers it again
// before any later message of the station. It passes every such error to
// report, with the message, and goes on. report may be nil.
//
// Run returns the error of the queue, or the error of ctx.
func (s *Server) Run(
	ctx context.Context,
	report func(queue.Message, error),
) error {
	for {
		delivery, err := s.receive(ctx)
		if err != nil {
			return err
		}

		err = s.settle(ctx, delivery)
		if err != nil && report != nil {
			report(delivery.Message(), err)
		}
	}
}

// Handle applies one gateway message: Connect, Frame or Closed.
//
// It returns an error that wraps [ErrBadMessage] when the message breaks
// the gateway contract, and the error of the registry, the routes, the
// queue or the engine as it is.
//
// Handle can take the same message twice, because the queue delivers at
// least once. A repeated Connect of the open connection opens it again in
// the engine and publishes its ConnectResult again.
//
// Every Frame and Closed carries the gateway node and the agreed
// subprotocol, so the server rebuilds the route of a connection it does
// not know from the message itself (docs/adr/0030 section 4).
func (s *Server) Handle(
	ctx context.Context,
	msg *gateway.GatewayMessage,
) error {
	conn := Conn{
		StationID:    msg.GetStationId(),
		ConnectionID: msg.GetConnectionId(),
		GatewayID:    msg.GetGatewayId(),
		Subprotocol:  msg.GetSubprotocol(),
	}

	err := checkEnvelope(conn)
	if err != nil {
		return err
	}

	switch body := msg.GetBody().(type) {
	case *gateway.GatewayMessage_Connect:
		return s.connect(ctx, conn, body.Connect.GetSubprotocols())
	case *gateway.GatewayMessage_Frame:
		return s.frame(ctx, conn, s.toFrame(body.Frame))
	case *gateway.GatewayMessage_Closed:
		return s.closed(ctx, conn, Closure{
			Code:   closeCode(body.Closed.GetCode()),
			Reason: body.Closed.GetReason(),
		})
	default:
		return errNoBody
	}
}

// Send puts a text frame for the station on conn. A version engine calls
// it. It returns an error that wraps [ErrOffline] when conn is no longer
// the open connection of its station, so a frame never reaches a newer
// connection that did not ask for it.
func (s *Server) Send(ctx context.Context, conn Conn, data []byte) error {
	route, err := s.Route(ctx, conn.StationID)
	if err != nil {
		return err
	}

	if !sameConnection(route, conn) {
		return fmt.Errorf(
			"link: %q connection %q: %w",
			conn.StationID, conn.ConnectionID, ErrOffline,
		)
	}

	return s.publish(ctx, route, &gateway.CoreMessage{
		StationId:    "",
		ConnectionId: "",
		GatewayId:    "",
		Body: &gateway.CoreMessage_Send{
			Send: &gateway.Send{Data: data},
		},
	})
}

// Route returns the open connection of the station, or an error that wraps
// [ErrOffline]. The Command API uses it to fail a command to an offline
// station at once.
func (s *Server) Route(ctx context.Context, stationID string) (Conn, error) {
	link, err := s.Routes.Link(ctx, stationID)
	if err != nil {
		return Conn{}, fmt.Errorf(wrapLink, err)
	}

	if !link.Open {
		return Conn{}, fmt.Errorf("link: %q: %w", stationID, ErrOffline)
	}

	return link.Conn, nil
}

// CheckNodes applies the gateway node heartbeats (docs/adr/0030 section
// 5). A node with no heartbeat for [NodeTimeout] is gone: the server ends
// all its connections and forgets the node. A node that restarted beats
// with a new boot id: the server ends its connections that are older than
// that boot id, since their sockets are gone. Connection ids and boot ids
// are UUIDs of version 7 made by the node, so their text order is their
// time order and the check needs no state.
//
// The core calls it at the heartbeat interval. A second call changes
// nothing.
func (s *Server) CheckNodes(ctx context.Context) error {
	nodes, err := s.Queue.Nodes(ctx)
	if err != nil {
		return fmt.Errorf("link: nodes: %w", err)
	}

	var errs []error

	for _, node := range nodes {
		errs = append(errs, s.checkNode(ctx, node))
	}

	return errors.Join(errs...)
}

func (s *Server) checkNode(ctx context.Context, node queue.Node) error {
	gone := node.Age >= NodeTimeout
	boot := strings.ToLower(node.Boot)

	err := s.endNode(ctx, node.ID, func(conn Conn) bool {
		return gone || strings.ToLower(conn.ConnectionID) < boot
	})
	if err != nil || !gone {
		return err
	}

	err = s.Queue.Forget(ctx, node.ID)
	if err != nil {
		return fmt.Errorf("link: forget: %w", err)
	}

	return nil
}

// receive returns the next delivery. It checks ctx first: a backend can
// hand out a waiting message even after ctx ended, and a released message
// comes back at once.
//
//nolint:ireturn // The port hands out a queue.Delivery.
func (s *Server) receive(ctx context.Context) (queue.Delivery, error) {
	err := ctx.Err()
	if err != nil {
		return nil, fmt.Errorf(wrapLink, err)
	}

	delivery, err := s.Queue.Receive(ctx)
	if err != nil {
		return nil, fmt.Errorf("link: receive: %w", err)
	}

	return delivery, nil
}

// endNode ends every connection of the gateway node for which stale is
// true.
func (s *Server) endNode(
	ctx context.Context,
	gatewayID string,
	stale func(Conn) bool,
) error {
	conns, err := s.Routes.Node(ctx, gatewayID)
	if err != nil {
		return fmt.Errorf(wrapLink, err)
	}

	var errs []error

	for _, conn := range conns {
		if stale(conn) {
			errs = append(errs, s.end(ctx, conn, Closure{
				Code: closeAbnormal, Reason: reasonNodeGone,
			}))
		}
	}

	return errors.Join(errs...)
}

// settle handles one delivery and acknowledges or releases it.
func (s *Server) settle(ctx context.Context, delivery queue.Delivery) error {
	var msg gateway.GatewayMessage

	err := proto.Unmarshal(delivery.Message().Body, &msg)
	if err != nil {
		err = fmt.Errorf("%w: %w", ErrBadMessage, err)
	} else {
		err = s.Handle(ctx, &msg)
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

func (s *Server) connect(
	ctx context.Context,
	conn Conn,
	offered []string,
) error {
	known, err := s.admit(ctx, conn.StationID)
	if err != nil {
		return err
	}

	if !known {
		return s.publish(ctx, conn, refused(statusNotFound))
	}

	// With no served subprotocol the answer is Accepted with an empty
	// one: the gateway completes the handshake without the header and
	// closes at once (OCPP-J 1.6 section 3.2, docs/adr/0030 section 1).
	conn.Subprotocol = s.pick(offered)
	if conn.Subprotocol == "" {
		return s.publish(ctx, conn, accepted(""))
	}

	taken, err := s.takeOver(ctx, conn, true, nil)
	if err != nil {
		return err
	}

	if taken == superseded {
		// A Connect of a connection that already closed: keep it closed.
		return s.publish(ctx, conn, closeBody(closeNormal, reasonReplaced))
	}

	// Open comes first, and again for a repeated Connect, so a failed
	// Open is retried when the queue delivers the Connect again.
	err = s.open(ctx, conn)
	if err != nil {
		return err
	}

	return s.publish(ctx, conn, accepted(conn.Subprotocol))
}

// toFrame returns the frame as the engine takes it, with the time the
// gateway received it, or now when the gateway gave none.
func (s *Server) toFrame(frame *gateway.Frame) Frame {
	receivedAt := frame.GetReceivedAt()
	if receivedAt == nil {
		return Frame{Data: frame.GetData(), ReceivedAt: s.now()}
	}

	return Frame{Data: frame.GetData(), ReceivedAt: receivedAt.AsTime()}
}

func (s *Server) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}

	return s.Now()
}

func (s *Server) frame(ctx context.Context, conn Conn, frame Frame) error {
	if _, ok := s.Engines[conn.Subprotocol]; !ok {
		// A Frame carries the subprotocol agreed on Connect, which the
		// core served. Another one cannot reach an engine.
		return nil
	}

	// When the server does not know the connection, for example after a
	// core restart with the in-memory store, the message describes it
	// (docs/adr/0030 section 4). The engine opens it before the route
	// is stored, so a failed Open stores nothing and the queue delivers
	// the Frame again.
	taken, err := s.takeOver(ctx, conn, false, s.open)
	if err != nil || taken == superseded {
		// A late Frame of a replaced or closed connection is dropped
		// (docs/adr/0013).
		return err
	}

	err = s.Engines[conn.Subprotocol].Frame(ctx, conn, frame)
	if err != nil {
		return fmt.Errorf("link: frame %s: %w", conn.Subprotocol, err)
	}

	return nil
}

// closeCode returns the close code of a Closed message. A number that is no
// WebSocket close code, which has 16 bits, counts as an abnormal closure.
func closeCode(code uint32) uint16 {
	if code == noCloseCode || code > math.MaxUint16 {
		return closeAbnormal
	}

	return uint16(code)
}

func (s *Server) closed(
	ctx context.Context,
	conn Conn,
	closure Closure,
) error {
	link, err := s.Routes.Link(ctx, conn.StationID)

	switch {
	case err == nil && link.Open && sameConnection(link.Conn, conn):
		return s.end(ctx, link.Conn, closure)
	case err == nil:
		// A repeated Closed, or a late one of a replaced connection
		// (docs/adr/0013).
		return nil
	case errors.Is(err, ErrOffline):
		// No record, for example after a core restart with the in-memory
		// store. The engine may still hold the session.
		return s.closeEngine(ctx, conn, closure)
	default:
		return fmt.Errorf(wrapLink, err)
	}
}

// takeOver results.
const (
	// tookOver: conn is now the open connection of its station.
	tookOver = iota
	// alreadyOpen: conn was already the open connection.
	alreadyOpen
	// superseded: conn is closed, or another connection is the last one.
	superseded
)

// takeOver makes conn the open connection of its station when [leave]
// lets it, connect telling whether conn comes from a Connect. It calls
// prepare, if not nil, before it stores conn, and reports which case
// applied.
func (s *Server) takeOver(
	ctx context.Context,
	conn Conn,
	connect bool,
	prepare func(context.Context, Conn) error,
) (int, error) {
	taken, err := s.leave(ctx, conn, connect)
	if err != nil || taken != tookOver {
		return taken, err
	}

	if prepare != nil {
		err = prepare(ctx, conn)
		if err != nil {
			return superseded, err
		}
	}

	err = s.Routes.Open(ctx, conn)
	if err != nil {
		return superseded, fmt.Errorf(wrapLink, err)
	}

	return tookOver, nil
}

// leave reports whether conn may become the open connection of its
// station, and closes the open one when conn replaces it.
//
// The newest connection is the one whose Connect came last in queue
// order (docs/adr/0030 section 4, docs/adr/0013). So a Connect always
// takes over, while a Frame or Closed takes over only when the server has
// no record of the station at all.
func (s *Server) leave(
	ctx context.Context,
	conn Conn,
	connect bool,
) (int, error) {
	last, err := s.Routes.Link(ctx, conn.StationID)

	switch {
	case errors.Is(err, ErrOffline):
		return tookOver, nil
	case err != nil:
		return superseded, fmt.Errorf(wrapLink, err)
	case sameConnection(last.Conn, conn) && last.Open:
		return alreadyOpen, nil
	case sameConnection(last.Conn, conn) || !connect:
		return superseded, nil
	case last.Open:
		return tookOver, s.replace(ctx, last.Conn)
	default:
		return tookOver, nil
	}
}

// replace closes old, the open connection of a station that connected
// again: the newest connection wins (docs/adr/0013).
func (s *Server) replace(ctx context.Context, old Conn) error {
	err := s.publish(ctx, old, closeBody(closeNormal, reasonReplaced))
	if err != nil {
		return err
	}

	return s.end(ctx, old, Closure{
		Code: closeNormal, Reason: reasonReplaced,
	})
}

// end ends the session of conn in the engine and marks conn closed. The
// engine comes first: when it fails, conn is still open, so the message that
// comes again ends it.
func (s *Server) end(ctx context.Context, conn Conn, closure Closure) error {
	err := s.closeEngine(ctx, conn, closure)
	if err != nil {
		return err
	}

	_, err = s.Routes.Close(ctx, conn)
	if err != nil {
		return fmt.Errorf(wrapLink, err)
	}

	return nil
}

func (s *Server) open(ctx context.Context, conn Conn) error {
	err := s.Engines[conn.Subprotocol].Open(ctx, conn)
	if err != nil {
		return fmt.Errorf("link: open %s: %w", conn.Subprotocol, err)
	}

	return nil
}

func (s *Server) closeEngine(
	ctx context.Context,
	conn Conn,
	closure Closure,
) error {
	engine, ok := s.Engines[conn.Subprotocol]
	if !ok {
		return nil
	}

	err := engine.Closed(ctx, conn, closure)
	if err != nil {
		return fmt.Errorf("link: closed %s: %w", conn.Subprotocol, err)
	}

	return nil
}

// admit reports whether the station may connect. It adds an unknown
// station to the registry when AdmitUnknown is set.
func (s *Server) admit(ctx context.Context, stationID string) (bool, error) {
	_, err := s.Registry.Station(ctx, stationID)
	if err == nil {
		return true, nil
	}

	if !errors.Is(err, registry.ErrUnknownStation) {
		return false, fmt.Errorf(wrapLink, err)
	}

	if !s.AdmitUnknown {
		return false, nil
	}

	err = s.Registry.Save(ctx, registry.Station{
		Identity:        stationID,
		Subprotocol:     "",
		SecurityProfile: noSecurityProfile,
	})
	if err != nil {
		return false, fmt.Errorf(wrapLink, err)
	}

	return true, nil
}

// pick returns the first subprotocol the station offered that the core
// serves, or "" when there is none. The station lists its subprotocols in
// order of preference (OCPP-J 1.6 section 3.2).
func (s *Server) pick(offered []string) string {
	for _, subprotocol := range offered {
		if _, ok := s.Engines[subprotocol]; ok {
			return subprotocol
		}
	}

	return ""
}

func (s *Server) publish(
	ctx context.Context,
	conn Conn,
	msg *gateway.CoreMessage,
) error {
	msg.StationId = conn.StationID
	msg.ConnectionId = conn.ConnectionID
	msg.GatewayId = conn.GatewayID

	body, err := proto.Marshal(msg)
	if err != nil {
		return fmt.Errorf("link: encode: %w", err)
	}

	err = s.Queue.Publish(ctx, queue.Message{
		StationID: conn.StationID,
		Node:      conn.GatewayID,
		Body:      body,
	})
	if err != nil {
		return fmt.Errorf("link: publish: %w", err)
	}

	return nil
}

// checkEnvelope returns an error that wraps ErrBadMessage when the
// envelope lacks a field that every gateway message carries.
func checkEnvelope(conn Conn) error {
	switch {
	case conn.StationID == "":
		return errNoStationID
	case conn.ConnectionID == "":
		return errNoConnectionID
	case conn.GatewayID == "":
		return errNoGatewayID
	default:
		return nil
	}
}

// sameConnection reports whether a and b name the same socket.
func sameConnection(a, b Conn) bool {
	return a.ConnectionID == b.ConnectionID && a.GatewayID == b.GatewayID
}

// accepted returns a ConnectResult that completes the upgrade with the
// subprotocol.
func accepted(subprotocol string) *gateway.CoreMessage {
	return &gateway.CoreMessage{
		StationId:    "",
		ConnectionId: "",
		GatewayId:    "",
		Body: &gateway.CoreMessage_ConnectResult{
			ConnectResult: &gateway.ConnectResult{
				Result: &gateway.ConnectResult_Accepted{
					Accepted: &gateway.Accepted{Subprotocol: subprotocol},
				},
			},
		},
	}
}

// refused returns a ConnectResult that refuses the upgrade with the HTTP
// status.
func refused(status uint32) *gateway.CoreMessage {
	return &gateway.CoreMessage{
		StationId:    "",
		ConnectionId: "",
		GatewayId:    "",
		Body: &gateway.CoreMessage_ConnectResult{
			ConnectResult: &gateway.ConnectResult{
				Result: &gateway.ConnectResult_Refused{
					Refused: &gateway.Refused{HttpStatus: status},
				},
			},
		},
	}
}

// closeBody returns a Close with the WebSocket close code and reason.
func closeBody(code uint32, reason string) *gateway.CoreMessage {
	return &gateway.CoreMessage{
		StationId:    "",
		ConnectionId: "",
		GatewayId:    "",
		Body: &gateway.CoreMessage_Close{
			Close: &gateway.Close{Code: code, Reason: reason},
		},
	}
}
