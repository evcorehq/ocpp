package link

import (
	"cmp"
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/evcorehq/ocppapi/gateway"
	"github.com/evcorehq/ocppcore"
	"github.com/evcorehq/ocppcore/registry"
	"github.com/evcorehq/ocppgateway/traceparent"
	"github.com/evcorehq/ocppqueue"
	"github.com/evcorehq/ocppsecurity"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/protobuf/proto"
)

// closeNormal is the WebSocket close code of a connection that a newer one of
// the same station replaced (docs/adr/0013), and of a station that was removed
// (RFC 6455 section 7.4.1).
const closeNormal = 1000

// closePolicy is the WebSocket close code of a connection that broke a rule
// of the core (RFC 6455 section 7.4.1).
const closePolicy = 1008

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

// statusUnauthorized refuses a station whose request does not match its
// password or its security profile (OCPP 1.6 Security Whitepaper,
// A00.FR.002 and A00.FR.207).
const statusUnauthorized = 401

// noStatus is the HTTP status of a station that may connect.
const noStatus = 0

// reasonRemoved is the close reason of a station that the Administration API
// removed.
const reasonRemoved = "station removed"

// reasonLate is the reason of a session that a late core started while another
// core ended the connection.
const reasonLate = "connection ended"

// reasonRefused is the close reason of a connection that its engine refused.
const reasonRefused = "refused by the CSMS"

// wrapLink wraps the error of a port.
const wrapLink = "link: %w"

// reasonReplaced is the close reason of a connection that a newer one of
// the same station replaced.
const reasonReplaced = "replaced by a newer connection"

// Errors of a gateway message that the server cannot apply. Each one
// wraps ErrBadMessage.
var (
	// ErrBadMessage reports a gateway message that breaks the gateway
	// contract, or that comes too late. The server drops it.
	ErrBadMessage = errors.New("bad gateway message")

	errNoStationID    = fmt.Errorf("%w: no station id", ErrBadMessage)
	errNoConnectionID = fmt.Errorf("%w: no connection id", ErrBadMessage)
	errNoGatewayID    = fmt.Errorf("%w: no gateway id", ErrBadMessage)
	errNoBootID       = fmt.Errorf("%w: no boot id", ErrBadMessage)
	errNoBody         = fmt.Errorf("%w: no body", ErrBadMessage)
	errLate           = fmt.Errorf("%w: the Connect is older than its upgrade "+
		"can last, or the clock of the gateway is behind", ErrBadMessage)
)

// Server is the core side of the gateway contract. Set every field before
// the first call; the zero value is not ready to use.
//
// A server serves the stations of one operator (docs/adr/0040). A [Hub] gives
// it their messages.
type Server struct {
	// Operator is the slug of the operator. Empty: the default operator.
	Operator string
	// Queue carries the gateway contract.
	Queue ocppqueue.Queue
	// Replies brings the result of [Server.Remove] back.
	Replies *Replies
	// Work does what [Server.Post] of any instance asked for. An error that
	// it returns makes the queue deliver the work again.
	Work func(ctx context.Context, stationID string, session []byte) error
	// Registry holds the stations that may connect. The server refuses any
	// other station with HTTP 404 (OCPP-J 1.6 section 3.2), and a station
	// that does not match its security profile or its password with HTTP
	// 401.
	Registry registry.Store
	// Routes keeps the open connection of each station.
	Routes Routes
	// Engines holds the version engine of each subprotocol the core
	// serves, keyed by subprotocol, for example "ocpp1.6".
	Engines map[string]Engine
	// Now returns the current time. The server uses it as the time of
	// receipt of a frame that carries none. Nil means time.Now.
	Now func() time.Time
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
	conn := connOf(msg)

	err := checkEnvelope(conn)
	if err != nil {
		return err
	}

	switch body := msg.GetBody().(type) {
	case *gateway.GatewayMessage_Connect:
		return s.connect(ctx, conn, body.Connect)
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
		OperatorSlug: "",
		StationId:    "",
		ConnectionId: "",
		GatewayId:    "",
		Traceparent:  "",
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

func (s *Server) connect(
	ctx context.Context,
	conn Conn,
	request *gateway.Connect,
) error {
	conn.Subprotocol = s.pick(request.GetSubprotocols())

	err := s.checkAge(ctx, conn)
	if err != nil {
		return err
	}

	conn, status, err := s.admit(ctx, conn, request)
	if err != nil {
		return err
	}

	if status != noStatus {
		trace.SpanFromContext(ctx).SetAttributes(
			refusedKey.Int64(int64(status)),
		)

		err = s.endRefused(ctx, conn)
		if err != nil {
			return err
		}

		return s.publish(ctx, conn, refused(status))
	}

	// With no served subprotocol the answer is Accepted with an empty
	// one: the gateway completes the handshake without the header and
	// closes at once (OCPP-J 1.6 section 3.2, docs/adr/0030 section 1).
	if conn.Subprotocol == "" {
		return s.publish(ctx, conn, accepted(""))
	}

	return s.accept(ctx, conn)
}

// endRefused ends conn when an earlier delivery of its Connect opened it: the
// gateway sends no Closed after a refusal.
func (s *Server) endRefused(ctx context.Context, conn Conn) error {
	route, err := s.Route(ctx, conn.StationID)

	switch {
	case errors.Is(err, ErrOffline):
		return nil
	case err != nil:
		return err
	case !sameConnection(route, conn):
		return nil
	default:
		return s.end(ctx, route, Closure{
			Code: closePolicy, Reason: reasonRefused,
		})
	}
}

// accept makes conn the connection of its station, and tells the gateway.
func (s *Server) accept(ctx context.Context, conn Conn) error {
	taken, err := s.takeOver(ctx, conn, true, nil)
	if err != nil {
		return err
	}

	if taken == superseded {
		// A Connect of a connection that already closed: keep it closed.
		return s.refuseReplaced(ctx, conn)
	}

	// Open comes before the ConnectResult, and again for a repeated Connect, so
	// a failed Open is retried when the queue delivers the Connect again.
	opened, err := s.openCurrent(ctx, conn)
	if err != nil || !opened {
		return err
	}

	err = s.publish(ctx, conn, accepted(conn.Subprotocol))
	if err != nil {
		return err
	}

	return s.settleAccepted(ctx, conn)
}

// connectLimit is the age from which a Connect has no upgrade behind it: the
// gateway has refused that one. It waits 10 seconds for the answer. The rest
// allows for clocks that differ.
const connectLimit = 20 * time.Second

// checkAge returns errLate when conn asks to replace an open connection,
// although its upgrade ended long ago, for example because no core ran. The
// open connection then stays. The gateway sends a Closed for conn too, which
// changes nothing.
//
// Without an open connection the Connect is handled as any other: there is
// nothing to lose, and the clock of the gateway can be wrong.
func (s *Server) checkAge(ctx context.Context, conn Conn) error {
	made, ok := timeOf(conn.ConnectionID)
	if !ok || now(s.Now).Sub(made) < connectLimit {
		return nil
	}

	route, err := s.Route(ctx, conn.StationID)

	switch {
	case errors.Is(err, ErrOffline):
		return nil
	case err == nil && !sameConnection(route, conn):
		return errLate
	default:
		return err
	}
}

// A UUID of version 7 starts with the Unix time in milliseconds, in 12
// hexadecimal digits, and then its version (RFC 9562 section 5.7).
const (
	timeDigits  = 12
	timeVersion = "7"
	hexadecimal = 16
	timeBits    = 64
)

// timeOf returns when a UUID of version 7 was made.
func timeOf(uuid string) (time.Time, bool) {
	digits := strings.ReplaceAll(uuid, "-", "")
	if len(digits) < timeDigits ||
		!strings.HasPrefix(digits[timeDigits:], timeVersion) {
		return time.Time{}, false
	}

	made, err := strconv.ParseInt(digits[:timeDigits], hexadecimal, timeBits)

	return time.UnixMilli(made), err == nil
}

// toFrame returns the frame as the engine takes it, with the time the
// gateway received it, or now when the gateway gave none.
func (s *Server) toFrame(frame *gateway.Frame) Frame {
	receivedAt := frame.GetReceivedAt()
	if receivedAt == nil {
		return Frame{Data: frame.GetData(), ReceivedAt: now(s.Now)}
	}

	return Frame{Data: frame.GetData(), ReceivedAt: receivedAt.AsTime()}
}

func (s *Server) frame(ctx context.Context, conn Conn, frame Frame) error {
	if _, ok := s.Engines[conn.Subprotocol]; !ok {
		// A Frame carries the subprotocol agreed on Connect, which the
		// core served. Another one cannot reach an engine.
		return nil
	}

	err := s.deliver(ctx, conn, frame, s.Engines[conn.Subprotocol].Frame)
	if errors.Is(err, ocppcore.ErrNoSession) {
		// This core hung while another one ended the connection, or the engine
		// lost the session of an open connection. The route tells.
		err = s.deliver(ctx, conn, frame, s.openAndFrame)
	}

	if errors.Is(err, ErrRefused) {
		return s.shut(
			ctx, conn, Closure{Code: closePolicy, Reason: reasonRefused},
		)
	}

	return err
}

// deliver gives a frame of conn to handle, if conn is the open connection of
// its station.
//
// When the server does not know the connection, for example after a core
// restart with the in-memory store, the message describes it (docs/adr/0030
// section 4). The engine opens it before the route is stored, so a failed Open
// stores nothing and the queue delivers the Frame again.
func (s *Server) deliver(
	ctx context.Context,
	conn Conn,
	frame Frame,
	handle func(context.Context, Conn, Frame) error,
) error {
	taken, err := s.takeOver(ctx, conn, false, s.open)
	if err != nil {
		return err
	}

	// A late Frame of a replaced, closed or removed connection is dropped
	// (docs/adr/0013). Its socket can still be open, for example when the
	// heartbeats of its node came too late, so the core closes it.
	switch taken {
	case superseded:
		return s.refuseReplaced(ctx, conn)
	case stationRemoved:
		return s.publish(ctx, conn, closeBody(closeNormal, reasonRemoved))
	default:
	}

	err = handle(ctx, conn, frame)
	if err != nil {
		return fmt.Errorf("link: frame %s: %w", conn.Subprotocol, err)
	}

	return nil
}

// openAndFrame starts the session of conn in its engine, and gives it frame.
// It does nothing for a connection that another core ends at the same moment
// (docs/adr/0043 section 1).
func (s *Server) openAndFrame(
	ctx context.Context,
	conn Conn,
	frame Frame,
) error {
	ended, err := s.ended(ctx, conn)
	if err != nil || ended {
		return err
	}

	opened, err := s.openCurrent(ctx, conn)
	if err != nil || !opened {
		return err
	}

	//nolint:wrapcheck // deliver wraps it.
	return s.Engines[conn.Subprotocol].Frame(ctx, conn, frame)
}

// openCurrent starts the session of conn, and reports whether conn is still the
// open connection of its station. Another core can end conn before this one
// starts the session, so a session that comes too late ends again
// (docs/adr/0043 section 1).
func (s *Server) openCurrent(ctx context.Context, conn Conn) (bool, error) {
	err := s.open(ctx, conn)
	if err != nil {
		return false, err
	}

	ended, err := s.ended(ctx, conn)
	if err != nil || !ended {
		return !ended, err
	}

	return false, s.closeLate(ctx, conn)
}

// refuseReplaced tells the gateway to close conn, which is no longer the
// connection of its station. It ends the session of conn first: one that came
// too late is still there when openCurrent failed after it started it.
func (s *Server) refuseReplaced(ctx context.Context, conn Conn) error {
	err := s.closeLate(ctx, conn)
	if err != nil {
		return err
	}

	return s.publish(ctx, conn, closeBody(closeNormal, reasonReplaced))
}

// closeLate ends the session of conn, if it has one, after conn closed.
func (s *Server) closeLate(ctx context.Context, conn Conn) error {
	return s.closeEngine(
		ctx, conn, Closure{Code: closeAbnormal, Reason: reasonLate},
	)
}

// ended reports whether conn is no longer the open connection of its station,
// or a core ends it now.
func (s *Server) ended(ctx context.Context, conn Conn) (bool, error) {
	last, err := s.Routes.Link(ctx, conn.StationID)
	if errors.Is(err, ErrOffline) {
		return true, nil
	}

	if err != nil {
		return false, fmt.Errorf(wrapLink, err)
	}

	return !last.Open || last.Ending || !sameConnection(last.Conn, conn), nil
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
		return s.closeUnrecorded(ctx, conn, closure)
	default:
		return fmt.Errorf(wrapLink, err)
	}
}

// closeUnrecorded ends the session of a connection without a record. The
// engine keeps nothing about a station that was removed.
func (s *Server) closeUnrecorded(
	ctx context.Context,
	conn Conn,
	closure Closure,
) error {
	connected, err := s.hasConnected(ctx, conn.StationID)
	if err != nil || !connected {
		return err
	}

	return s.closeEngine(ctx, conn, closure)
}

// takeOver results.
const (
	// tookOver: conn is now the open connection of its station.
	tookOver = iota
	// alreadyOpen: conn was already the open connection.
	alreadyOpen
	// superseded: conn is closed, or another connection is the last one.
	superseded
	// stationRemoved: conn is of a station that was removed since.
	stationRemoved
)

// takeOver makes conn the open connection of its station when [makeRoom]
// lets it, connect telling whether conn comes from a Connect. It calls
// prepare, if not nil, before it stores conn, and reports which case
// applied.
func (s *Server) takeOver(
	ctx context.Context,
	conn Conn,
	connect bool,
	prepare func(context.Context, Conn) error,
) (int, error) {
	taken, err := s.makeRoom(ctx, conn, connect)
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

// makeRoom reports whether conn may become the open connection of its
// station, and closes the open one when conn replaces it.
//
// The newest connection is the one whose Connect came last in queue
// order (docs/adr/0030 section 4, docs/adr/0013). So a Connect always
// takes over, while a Frame takes over only when the server has no record of
// the station at all. A Frame of the open connection settles the security
// profile that waits.
func (s *Server) makeRoom(
	ctx context.Context,
	conn Conn,
	connect bool,
) (int, error) {
	last, err := s.Routes.Link(ctx, conn.StationID)

	switch {
	case errors.Is(err, ErrOffline) && connect:
		return tookOver, nil
	case errors.Is(err, ErrOffline):
		return s.makeRoomUnrecorded(ctx, conn)
	case err != nil:
		return superseded, fmt.Errorf(wrapLink, err)
	case connect:
		return s.makeRoomFor(ctx, conn, last)
	case last.Open && sameConnection(last.Conn, conn):
		return alreadyOpen, s.settleProfile(ctx, last.Conn)
	default:
		return superseded, nil
	}
}

// makeRoomFor is makeRoom for a Connect of a station with the record last.
func (s *Server) makeRoomFor(
	ctx context.Context,
	conn Conn,
	last Link,
) (int, error) {
	switch {
	case !sameConnection(last.Conn, conn):
		return tookOver, s.replace(ctx, last)
	case last.Open:
		return alreadyOpen, nil
	default:
		return superseded, nil
	}
}

// makeRoomUnrecorded is makeRoom for a Frame of a station without any record.
// The Frame can come from a station that was removed, also when the CSMS
// created it again since: then it must not take over.
func (s *Server) makeRoomUnrecorded(
	ctx context.Context,
	conn Conn,
) (int, error) {
	connected, err := s.hasConnected(ctx, conn.StationID)
	if err != nil {
		return superseded, err
	}

	if !connected {
		return stationRemoved, nil
	}

	return tookOver, nil
}

// replace closes old, the last connection of a station that connected again,
// when it is still open: the newest connection wins (docs/adr/0013).
func (s *Server) replace(ctx context.Context, old Link) error {
	if !old.Open {
		return nil
	}

	return s.shut(
		ctx, old.Conn, Closure{Code: closeNormal, Reason: reasonReplaced},
	)
}

// shut closes the socket of conn and ends its session.
func (s *Server) shut(ctx context.Context, conn Conn, closure Closure) error {
	err := s.publish(ctx, conn, closeBody(uint32(closure.Code), closure.Reason))
	if err != nil {
		return err
	}

	return s.end(ctx, conn, closure)
}

// end ends the session of conn in the engine and marks conn closed. The
// engine comes first: when it fails, conn is still open, so the message that
// comes again ends it. The mark of End keeps a late core from starting the
// session again in between.
func (s *Server) end(ctx context.Context, conn Conn, closure Closure) error {
	err := s.Routes.End(ctx, conn)
	if err != nil {
		return fmt.Errorf(wrapLink, err)
	}

	err = s.closeEngine(ctx, conn, closure)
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

// admit checks the connection request of a station against the registry. It
// returns noStatus when the station may connect, and else the HTTP status
// that refuses it. It records what the connection shows: the subprotocol,
// and the new password or profile that the station uses now. The connection
// that it returns has the profile that waits for a Frame.
func (s *Server) admit(
	ctx context.Context,
	conn Conn,
	connect *gateway.Connect,
) (Conn, uint32, error) {
	request := registry.Request{
		Identity:      conn.StationID,
		Authorization: connect.GetAuthorization(),
		Certificate:   clientCertificate(connect),
		TLS:           connect.GetTls(),
	}

	station, err := s.Registry.Station(ctx, conn.StationID)
	if errors.Is(err, registry.ErrUnknownStation) || !s.allows(conn) {
		return conn, statusNotFound, nil
	}

	if err != nil {
		return conn, noStatus, fmt.Errorf(wrapLink, err)
	}

	admitted, pending, err := s.admitted(ctx, conn, station, request)
	if err != nil {
		//nolint:nilerr // a refusal, no fault
		return conn, statusUnauthorized, nil
	}

	if admitted.Equal(station) {
		conn.PendingProfile = pending

		return conn, noStatus, nil
	}

	return s.recordAdmission(ctx, conn, request)
}

// errProfile reports a security profile that the OCPP version does not allow.
var errProfile = errors.New("link: security profile not allowed")

// admitted returns the station after the connection of request, or an error
// when the registry or the OCPP version of conn refuses it. The profile is the
// new one that waits for a Frame, or profile 0.
func (s *Server) admitted(
	ctx context.Context,
	conn Conn,
	station registry.Station,
	request registry.Request,
) (registry.Station, ocppsecurity.Profile, error) {
	admitted, err := station.Admit(request)
	if err != nil {
		return station, noProfile, fmt.Errorf(wrapLink, err)
	}

	engine, served := s.Engines[conn.Subprotocol]
	if served && !engine.AllowsProfile(ctx, conn, admitted.SecurityProfile) {
		return station, noProfile, errProfile
	}

	admitted, pending := holdProfile(station, admitted)

	return connectedWith(admitted, conn.Subprotocol), pending, nil
}

// allows reports whether the version of conn allows its station identity. The
// registry serves every version, and one version can allow an identity that
// another one does not. The CSMS cannot recognize such a station (OCPP 2.0.1
// Part 4, section 3.2).
func (s *Server) allows(conn Conn) bool {
	engine, served := s.Engines[conn.Subprotocol]

	return !served || engine.Allows(conn.StationID)
}

// The chain of client certificates starts with the one of the station.
const (
	noCertificates     = 0
	stationCertificate = 0
)

// clientCertificate returns the certificate of the station, which is the
// first one of its chain. It returns nil when the station sent none, or one
// that nobody can read: neither fits a station.
func clientCertificate(connect *gateway.Connect) *x509.Certificate {
	chain := connect.GetClientCertificates()
	if len(chain) == noCertificates {
		return nil
	}

	certificate, err := x509.ParseCertificate(chain[stationCertificate])
	if err != nil {
		return nil
	}

	return certificate
}

// recordAdmission checks request again on the station as it is now, so it
// never undoes a change that came in between. It refuses the station when the
// change does not allow the request any more, for example a higher security
// profile of another connection: "the CSMS SHALL NOT allow the Charging Station
// to connect with a lower security profile anymore" (A05.FR.07).
func (s *Server) recordAdmission(
	ctx context.Context,
	conn Conn,
	request registry.Request,
) (Conn, uint32, error) {
	status := uint32(noStatus)

	err := s.Registry.Update(ctx, conn.StationID,
		func(station registry.Station) registry.Station {
			admitted, pending, err := s.admitted(ctx, conn, station, request)
			if err != nil {
				status = statusUnauthorized

				return station
			}

			conn.PendingProfile = pending

			return admitted
		},
	)
	if errors.Is(err, registry.ErrUnknownStation) {
		return conn, statusNotFound, nil
	}

	if err != nil {
		return conn, noStatus, fmt.Errorf(wrapLink, err)
	}

	return conn, status, nil
}

// connectedWith returns the station after a connection with subprotocol. An
// empty one means that the core serves none that the station offered.
func connectedWith(
	station registry.Station,
	subprotocol string,
) registry.Station {
	if subprotocol != "" {
		station.Subprotocol = subprotocol
	}

	return station
}

// hasConnected reports whether the registry has the station, and the station
// connected before. A new station has no connection: a message of one belongs
// to a deleted station with the same identity.
func (s *Server) hasConnected(
	ctx context.Context,
	stationID string,
) (bool, error) {
	stored, err := s.Registry.Station(ctx, stationID)
	if errors.Is(err, registry.ErrUnknownStation) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf(wrapLink, err)
	}

	return stored.Subprotocol != "", nil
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

// slug returns the slug of the operator of the server.
func (s *Server) slug() string {
	return cmp.Or(s.Operator, gateway.DefaultOperator)
}

func (s *Server) publish(
	ctx context.Context,
	conn Conn,
	msg *gateway.CoreMessage,
) error {
	return publish(ctx, s.Queue, s.Operator, conn, msg)
}

// publish sends msg to the gateway node of conn, a connection of a station of
// the operator with the slug.
func publish(
	ctx context.Context,
	target ocppqueue.Queue,
	slug string,
	conn Conn,
	msg *gateway.CoreMessage,
) error {
	msg.OperatorSlug = slug
	msg.StationId = conn.StationID
	msg.ConnectionId = conn.ConnectionID
	msg.GatewayId = conn.GatewayID
	msg.Traceparent = traceparent.FromContext(ctx)

	body, err := proto.Marshal(msg)
	if err != nil {
		return fmt.Errorf("link: encode: %w", err)
	}

	err = target.Publish(
		ctx, gateway.NodeDestination(conn.GatewayID, conn.BootID),
		ocppqueue.Message{
			Key: gateway.StationKey(slug, conn.StationID), Body: body,
		},
	)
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
	default:
		return checkNode(conn)
	}
}

// checkNode returns an error that wraps ErrBadMessage when the message does
// not name the run of its gateway node.
func checkNode(conn Conn) error {
	switch {
	case conn.GatewayID == "":
		return errNoGatewayID
	case conn.BootID == "":
		return errNoBootID
	default:
		return nil
	}
}

// sameConnection reports whether a and b name the same socket.
func sameConnection(a, b Conn) bool {
	return a.ConnectionID == b.ConnectionID && a.GatewayID == b.GatewayID
}

// frameHandled returns a FrameHandled for frame.
func frameHandled(frame *gateway.Frame) *gateway.CoreMessage {
	return &gateway.CoreMessage{
		OperatorSlug: "",
		StationId:    "",
		ConnectionId: "",
		GatewayId:    "",
		Traceparent:  "",
		Body: &gateway.CoreMessage_FrameHandled{
			FrameHandled: &gateway.FrameHandled{Number: frame.GetNumber()},
		},
	}
}

// accepted returns a ConnectResult that completes the upgrade with the
// subprotocol.
func accepted(subprotocol string) *gateway.CoreMessage {
	return &gateway.CoreMessage{
		OperatorSlug: "",
		StationId:    "",
		ConnectionId: "",
		GatewayId:    "",
		Traceparent:  "",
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
		OperatorSlug: "",
		StationId:    "",
		ConnectionId: "",
		GatewayId:    "",
		Traceparent:  "",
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
		OperatorSlug: "",
		StationId:    "",
		ConnectionId: "",
		GatewayId:    "",
		Traceparent:  "",
		Body: &gateway.CoreMessage_Close{
			Close: &gateway.Close{Code: code, Reason: reason},
		},
	}
}
