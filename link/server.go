package link

import (
	"context"
	"errors"
	"fmt"

	"github.com/evcorehq/ocpp/registry"
	"github.com/evcorehq/ocppapi/gateway"
)

// WebSocket close codes the server sends (RFC 6455 section 7.4.1).
const (
	// closeNormal closes the older connection of a station that connected
	// again (docs/adr/0013).
	closeNormal = 1000
	// closeProtocolError closes a connection whose station offered no
	// subprotocol that the core serves (OCPP-J 1.6 section 3.2).
	closeProtocolError = 1002
)

// HTTP statuses of a refused Connect.
const (
	// statusNotFound refuses a station that the registry does not know
	// (OCPP-J 1.6 section 3.2).
	statusNotFound = 404
)

// noSecurityProfile is the security profile of a station that has not
// connected yet.
const noSecurityProfile = 0

// wrapLink wraps the error of a port.
const wrapLink = "link: %w"

// Close reasons the server sends.
const (
	reasonReplaced      = "replaced by a newer connection"
	reasonNoSubprotocol = "no supported subprotocol"
)

// Errors of a gateway message that the server cannot apply. Each one
// wraps ErrBadMessage.
var (
	// ErrBadMessage reports a gateway message that breaks the gateway
	// contract. The server drops it.
	ErrBadMessage = errors.New("bad gateway message")

	errNoStationID    = fmt.Errorf("%w: no station id", ErrBadMessage)
	errNoConnectionID = fmt.Errorf("%w: no connection id", ErrBadMessage)
	errNoGatewayID    = fmt.Errorf(
		"%w: connect without gateway id",
		ErrBadMessage,
	)
	errNoBody = fmt.Errorf("%w: no body", ErrBadMessage)
)

// Server is the core side of the gateway contract. Set every field before
// the first call; the zero value is not ready to use.
type Server struct {
	// Queue carries the gateway contract.
	Queue Queue
	// Registry holds the stations the engine knows.
	Registry registry.Store
	// Routes keeps the open connection of each station.
	Routes Routes
	// Engines holds the version engine of each subprotocol the core
	// serves, keyed by subprotocol, for example "ocpp1.6".
	Engines map[string]Engine
	// AdmitUnknown makes the server accept a station that the registry
	// does not know, and add it to the registry. When false, the server
	// refuses such a station with HTTP 404 (OCPP-J 1.6 section 3.2).
	//
	// Proposal: the M1 core sets it, because the Administration API that
	// adds stations comes in M2.
	AdmitUnknown bool
}

// Run reads gateway messages from the queue and handles each one with
// [Server.Handle], until ctx ends or the queue fails. It passes the error
// of each message that it could not handle to report, with the message,
// and goes on with the next one. report may be nil.
//
// Run returns the error of the queue, or the error of ctx.
func (s *Server) Run(
	ctx context.Context,
	report func(*gateway.GatewayMessage, error),
) error {
	for {
		msg, err := s.Queue.Receive(ctx)
		if err != nil {
			return fmt.Errorf("link: receive: %w", err)
		}

		err = s.Handle(ctx, msg)
		if err != nil && report != nil {
			report(msg, err)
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
// least once. A second Connect of the open connection publishes its
// ConnectResult again and does not open the session twice.
func (s *Server) Handle(
	ctx context.Context,
	msg *gateway.GatewayMessage,
) error {
	conn := Conn{
		StationID:    msg.GetStationId(),
		ConnectionID: msg.GetConnectionId(),
		GatewayID:    "",
		Subprotocol:  "",
	}

	if conn.StationID == "" {
		return errNoStationID
	}

	if conn.ConnectionID == "" {
		return errNoConnectionID
	}

	switch body := msg.GetBody().(type) {
	case *gateway.GatewayMessage_Connect:
		conn.GatewayID = body.Connect.GetGatewayId()
		if conn.GatewayID == "" {
			return errNoGatewayID
		}

		return s.connect(ctx, conn, body.Connect.GetSubprotocols())
	case *gateway.GatewayMessage_Frame:
		return s.frame(ctx, conn, body.Frame.GetData())
	case *gateway.GatewayMessage_Closed:
		return s.closed(ctx, conn)
	default:
		return errNoBody
	}
}

// Send puts a text frame for the station on conn. A version engine calls
// it. It returns an error that wraps [ErrOffline] when conn is no longer
// the open connection of its station, so a frame never reaches a newer
// connection that did not ask for it.
func (s *Server) Send(ctx context.Context, conn Conn, data []byte) error {
	current, err := s.current(ctx, conn)
	if err != nil {
		return err
	}

	return s.publish(ctx, current, &gateway.CoreMessage{
		StationId:    "",
		ConnectionId: "",
		Body: &gateway.CoreMessage_Send{
			Send: &gateway.Send{Data: data},
		},
	})
}

// Route returns the open connection of the station, or an error that wraps
// [ErrOffline]. The Command API uses it to fail a command to an offline
// station at once.
func (s *Server) Route(ctx context.Context, stationID string) (Conn, error) {
	conn, err := s.Routes.Route(ctx, stationID)
	if err != nil {
		return Conn{}, fmt.Errorf(wrapLink, err)
	}

	return conn, nil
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

	conn.Subprotocol = s.pick(offered)
	if conn.Subprotocol == "" {
		return s.refuseSubprotocol(ctx, conn)
	}

	repeated, err := s.takeOver(ctx, conn)
	if err != nil {
		return err
	}

	err = s.publish(ctx, conn, accepted(conn.Subprotocol))
	if err != nil || repeated {
		return err
	}

	err = s.Engines[conn.Subprotocol].Open(ctx, conn)
	if err != nil {
		return fmt.Errorf("link: open %s: %w", conn.Subprotocol, err)
	}

	return nil
}

// refuseSubprotocol answers a station that offered no subprotocol the
// core serves: OCPP-J 1.6 section 3.2 says to complete the handshake
// without the header, then close the connection at once.
func (s *Server) refuseSubprotocol(ctx context.Context, conn Conn) error {
	err := s.publish(ctx, conn, accepted(""))
	if err != nil {
		return err
	}

	return s.publish(
		ctx, conn, closeBody(closeProtocolError, reasonNoSubprotocol),
	)
}

// takeOver makes conn the open connection of its station. It closes the
// older connection, because the newest wins (docs/adr/0013). It reports
// whether conn was already the open connection: a repeated Connect.
func (s *Server) takeOver(ctx context.Context, conn Conn) (bool, error) {
	old, err := s.Routes.Route(ctx, conn.StationID)
	if err == nil && old == conn {
		return true, nil
	}

	if err == nil {
		err = s.replace(ctx, old)
		if err != nil {
			return false, err
		}
	} else if !errors.Is(err, ErrOffline) {
		return false, fmt.Errorf(wrapLink, err)
	}

	err = s.Routes.Save(ctx, conn)
	if err != nil {
		return false, fmt.Errorf(wrapLink, err)
	}

	return false, nil
}

// replace closes old, the open connection of a station that connected
// again: the newest connection wins (docs/adr/0013).
func (s *Server) replace(ctx context.Context, old Conn) error {
	err := s.publish(ctx, old, closeBody(closeNormal, reasonReplaced))
	if err != nil {
		return err
	}

	return s.end(ctx, old)
}

func (s *Server) frame(ctx context.Context, conn Conn, data []byte) error {
	current, err := s.current(ctx, conn)
	if errors.Is(err, ErrOffline) {
		// A late Frame of a closed or replaced connection
		// (docs/adr/0013).
		return nil
	}

	if err != nil {
		return err
	}

	err = s.Engines[current.Subprotocol].Frame(ctx, current, data)
	if err != nil {
		return fmt.Errorf("link: frame %s: %w", current.Subprotocol, err)
	}

	return nil
}

func (s *Server) closed(ctx context.Context, conn Conn) error {
	current, err := s.current(ctx, conn)
	if errors.Is(err, ErrOffline) {
		// Already closed or replaced.
		return nil
	}

	if err != nil {
		return err
	}

	removed, err := s.Routes.Delete(
		ctx,
		current.StationID,
		current.ConnectionID,
	)
	if err != nil {
		return fmt.Errorf(wrapLink, err)
	}

	if !removed {
		return nil
	}

	return s.closeEngine(ctx, current)
}

// end removes the route of conn and ends its session in the engine.
func (s *Server) end(ctx context.Context, conn Conn) error {
	_, err := s.Routes.Delete(ctx, conn.StationID, conn.ConnectionID)
	if err != nil {
		return fmt.Errorf(wrapLink, err)
	}

	return s.closeEngine(ctx, conn)
}

func (s *Server) closeEngine(ctx context.Context, conn Conn) error {
	engine, ok := s.Engines[conn.Subprotocol]
	if !ok {
		return nil
	}

	err := engine.Closed(ctx, conn)
	if err != nil {
		return fmt.Errorf("link: closed %s: %w", conn.Subprotocol, err)
	}

	return nil
}

// current returns the open connection of conn's station when it is conn's
// connection, and an error that wraps ErrOffline otherwise.
func (s *Server) current(ctx context.Context, conn Conn) (Conn, error) {
	route, err := s.Route(ctx, conn.StationID)
	if err != nil {
		return Conn{}, err
	}

	if route.ConnectionID != conn.ConnectionID {
		return Conn{}, fmt.Errorf(
			"link: %q connection %q: %w",
			conn.StationID, conn.ConnectionID, ErrOffline,
		)
	}

	return route, nil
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

	err := s.Queue.Publish(ctx, conn.GatewayID, msg)
	if err != nil {
		return fmt.Errorf("link: publish: %w", err)
	}

	return nil
}

// accepted returns a ConnectResult that completes the upgrade with the
// subprotocol.
func accepted(subprotocol string) *gateway.CoreMessage {
	return &gateway.CoreMessage{
		StationId:    "",
		ConnectionId: "",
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
		Body: &gateway.CoreMessage_Close{
			Close: &gateway.Close{Code: code, Reason: reason},
		},
	}
}
