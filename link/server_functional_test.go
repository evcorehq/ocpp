//go:build !unit && !integration

package link

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"fmt"
	"maps"
	"math/big"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/ocppapi/gateway"
	"github.com/evcorehq/ocppcore"
	"github.com/evcorehq/ocppcore/registry"
	"github.com/evcorehq/ocppqueue"
	"github.com/evcorehq/ocppqueue/memory"
	"github.com/evcorehq/ocppsecurity"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	ocpp16  = "ocpp1.6"
	ocpp201 = "ocpp2.0.1"
	station = "CS001"
	secured = "CS009"
	// otherOpen is a second station with a connection.
	otherOpen = "CS002"
	// elsewhere is a station on the other gateway node.
	elsewhere = "CS003"
	gatewayA  = "gateway-a"
	gatewayB  = "gateway-b"
	// Connection ids and a boot id: UUIDs of version 7, in time order
	// (docs/adr/0030 section 1).
	firstConn = "019b4000-0000-7000-8000-000000000001"
	bootID    = "019b4000-0000-7000-8000-000000000002"
	newerConn = "019b4000-0000-7000-8000-000000000003"
)

// madeAt is the time in the connection ids, in Unix milliseconds.
const madeAt = 0x019b40000000

// heartbeat is a CALL in the layout of OCPP-J 1.6 section 4.2.1. The
// server passes it on unread.
const heartbeat = `[2,"19223201","Heartbeat",{}]`

// Counts, positions and codes the tests compare with.
const (
	noMessages    = 0
	oneMessage    = 1
	first         = 0
	second        = 1
	third         = 2
	readUnix      = 1_797_858_000
	normalClosure = 1000
	frameNumber   = 7
	quiet         = 50 * time.Millisecond
	reports       = 2
	longest       = time.Second
)

// Engine methods, as fixture.methods names them.
const (
	opened = "Open "
	framed = "Frame "
	closed = "Closed "
)

// Test failure texts.
const (
	wantBroken = "Handle: %v, want errBroken"
)

var errBroken = errors.New("broken")

// brokenQueue is a queue whose Publish fails while publishErr is set.
type brokenQueue struct {
	ocppqueue.Queue

	publishErr error
}

func (q *brokenQueue) Publish(
	ctx context.Context,
	destination string,
	msg ocppqueue.Message,
) error {
	if q.publishErr != nil {
		return q.publishErr
	}

	//nolint:wrapcheck // a pass-through
	return q.Queue.Publish(ctx, destination, msg)
}

// brokenNodes is a store whose Nodes or Forget fail.
type brokenNodes struct {
	store     *MemoryNodes
	nodesErr  error
	forgetErr error
}

func (n *brokenNodes) Beat(
	ctx context.Context, gatewayID, bootID string,
) error {
	return n.store.Beat(ctx, gatewayID, bootID)
}

func (n *brokenNodes) Nodes(ctx context.Context) ([]Node, error) {
	if n.nodesErr != nil {
		return nil, n.nodesErr
	}

	return n.store.Nodes(ctx)
}

func (n *brokenNodes) Forget(ctx context.Context, node Node) error {
	if n.forgetErr != nil {
		return n.forgetErr
	}

	return n.store.Forget(ctx, node)
}

// call is one call the server made on an engine.
type call struct {
	receivedAt time.Time
	method     string
	conn       Conn
	data       string
}

// fakeEngine records the calls of the server. It fails each call while
// err is set.
type fakeEngine struct {
	calls []call
	err   error
	// frameErr is the error of Frame alone.
	frameErr error
	// lost tells that the engine has no session until the next Open. Frame then
	// calls ended, if not nil, as another core that ended the connection.
	lost  bool
	ended func()
	// opening and closing, if not nil, run while Open starts the session and
	// while Closed ends it.
	opening, closing func()
	// forbidden is the one identity that the engine does not allow.
	forbidden string
	// secure refuses security profile 0.
	secure bool
}

func (e *fakeEngine) Allows(stationID string) bool {
	return stationID != e.forbidden
}

func (e *fakeEngine) AllowsProfile(
	_ context.Context, _ Conn, profile ocppsecurity.Profile,
) bool {
	return !e.secure || profile != ocppsecurity.ProfileNone
}

func (e *fakeEngine) Open(_ context.Context, conn Conn) error {
	e.calls = append(
		e.calls,
		call{method: "Open", conn: conn, data: "", receivedAt: time.Time{}},
	)
	e.lost = false

	if e.opening != nil {
		e.opening()
	}

	return e.err
}

func (e *fakeEngine) Frame(_ context.Context, conn Conn, frame Frame) error {
	e.calls = append(e.calls, call{
		method:     "Frame",
		conn:       conn,
		data:       string(frame.Data),
		receivedAt: frame.ReceivedAt,
	})

	if e.lost {
		if e.ended != nil {
			e.ended()
		}

		return ocppcore.ErrNoSession
	}

	return errors.Join(e.err, e.frameErr)
}

func (e *fakeEngine) Closed(
	_ context.Context, conn Conn, closure Closure,
) error {
	e.calls = append(e.calls, call{
		method: "Closed", conn: conn, receivedAt: time.Time{},
		data: fmt.Sprint(closure.Code, " ", closure.Reason),
	})

	if e.closing != nil {
		e.closing()
	}

	return e.err
}

// What the certificate of a station holds.
const (
	serialNumber = "SN-0001"
	organization = "Example CPO"
)

type fixture struct {
	server   *Server
	hub      *Hub
	broker   *memory.Broker
	queue    *brokenQueue
	nodes    *brokenNodes
	engine   *fakeEngine
	registry *registry.Memory
}

// newFixture returns a server with one 1.6 engine and the station CS001
// in the registry, on an in-memory queue.
func newFixture(t *testing.T) fixture {
	t.Helper()

	broker := memory.NewBroker()

	fix := fixture{
		server: nil,
		hub:    nil,
		broker: broker,
		queue:  &brokenQueue{Queue: broker.Open(), publishErr: nil},
		nodes: &brokenNodes{
			store: new(MemoryNodes), nodesErr: nil, forgetErr: nil,
		},
		engine: &fakeEngine{
			calls: nil, err: nil, frameErr: nil, lost: false, ended: nil,
			opening: nil, closing: nil, forbidden: "", secure: false,
		},
		registry: &registry.Memory{},
	}

	fix.add(t, registry.New(station))

	fix.server = &Server{
		Queue:    fix.queue,
		Replies:  NewReplies(fix.queue),
		Work:     nil,
		Registry: fix.registry,
		Routes:   new(MemoryRoutes),
		Engines:  map[string]Engine{ocpp16: fix.engine},
		Now:      func() time.Time { return time.UnixMilli(madeAt) },
		Operator: "",
	}
	fix.hub = &Hub{
		Queue: fix.queue,
		Nodes: fix.nodes,
		Operators: fakeOperators{
			gateway.DefaultOperator: fix.server,
		},
		Now:       nil,
		Telemetry: nil,
	}

	return fix
}

// fakeOperators holds the server of each operator by its slug.
type fakeOperators map[string]*Server

func (o fakeOperators) Server(_ context.Context, slug string) (*Server, error) {
	server, ok := o[slug]
	if !ok {
		return nil, fmt.Errorf("%q: %w", slug, operator.ErrUnknown)
	}

	return server, nil
}

func (o fakeOperators) OnNode(context.Context, string) ([]string, error) {
	return slices.Sorted(maps.Keys(o)), nil
}

// add puts a station in the registry.
func (fix fixture) add(t *testing.T, added registry.Station) {
	t.Helper()

	err := fix.registry.Create(context.Background(), added)
	if err != nil {
		t.Fatalf("registry: %v", err)
	}
}

// connectedBefore notes in the registry that the station connected before, as a
// restart of the core leaves it.
func (fix fixture) connectedBefore(t *testing.T) {
	t.Helper()

	err := fix.registry.Update(t.Context(), station,
		func(stored registry.Station) registry.Station {
			stored.Subprotocol = ocpp16

			return stored
		},
	)
	if err != nil {
		t.Fatalf("registry: %v", err)
	}
}

func envelope(stationID, connID, gatewayID string) *gateway.GatewayMessage {
	return &gateway.GatewayMessage{
		OperatorSlug: "",
		Traceparent:  "",
		StationId:    stationID,
		ConnectionId: connID,
		GatewayId:    gatewayID,
		BootId:       bootID,
		Subprotocol:  "",
		Body:         nil,
	}
}

func connectMsg(
	stationID, connID, gatewayID string,
	subprotocols ...string,
) *gateway.GatewayMessage {
	msg := envelope(stationID, connID, gatewayID)
	connect := &gateway.Connect{ //nolint:exhaustruct_v5 // a deprecated field
		Subprotocols:       subprotocols,
		Tls:                false,
		ClientCertificates: nil,
		Authorization:      "",
	}
	msg.Body = &gateway.GatewayMessage_Connect{Connect: connect}

	return msg
}

func frameMsg(stationID, connID, gatewayID string) *gateway.GatewayMessage {
	msg := envelope(stationID, connID, gatewayID)
	msg.Subprotocol = ocpp16
	msg.Body = &gateway.GatewayMessage_Frame{
		Frame: &gateway.Frame{
			Data: []byte(heartbeat), ReceivedAt: nil, Number: frameNumber,
		},
	}

	return msg
}

func closedMsg(connID, gatewayID string) *gateway.GatewayMessage {
	msg := envelope(station, connID, gatewayID)
	msg.Subprotocol = ocpp16
	msg.Body = &gateway.GatewayMessage_Closed{Closed: &gateway.Closed{
		Code: normalClosure, Reason: "",
	}}

	return msg
}

func (fix fixture) handle(t *testing.T, msg *gateway.GatewayMessage) {
	t.Helper()

	err := fix.server.Handle(context.Background(), msg)
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
}

// next returns the next message the core sent to the gateway node.
func (fix fixture) next(t *testing.T, node string) *gateway.CoreMessage {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), longest)
	defer cancel()

	delivery, err := fix.broker.Open().Receive(
		ctx, gateway.NodeDestination(node, bootID),
	)
	if err != nil {
		t.Fatalf("no message for %s: %v", node, err)
	}

	var msg gateway.CoreMessage

	err = proto.Unmarshal(delivery.Message().Body, &msg)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}

	err = delivery.Ack(ctx)
	if err != nil {
		t.Fatalf("ack: %v", err)
	}

	key := gateway.StationKey(msg.GetOperatorSlug(), msg.GetStationId())
	if msg.GetGatewayId() != node || delivery.Message().Key != key {
		t.Errorf("message for %s names node %q, with the key %q",
			node, msg.GetGatewayId(), delivery.Message().Key)
	}

	return &msg
}

// none checks that the core sent nothing more to gatewayA.
func (fix fixture) none(t *testing.T) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), quiet)
	defer cancel()

	delivery, err := fix.broker.Open().Receive(
		ctx, gateway.NodeDestination(gatewayA, bootID),
	)
	if err == nil {
		t.Errorf("unexpected message for %s: %v", gatewayA, delivery.Message())
	}
}

func (fix fixture) methods() []string {
	methods := make([]string, noMessages, len(fix.engine.calls))
	for _, c := range fix.engine.calls {
		methods = append(methods, c.method+" "+c.conn.ConnectionID)
	}

	return methods
}

func (fix fixture) wantMethods(t *testing.T, want ...string) {
	t.Helper()

	if got := fix.methods(); !slices.Equal(got, want) {
		t.Errorf("engine calls %v, want %v", got, want)
	}
}

func wantAccepted(t *testing.T, msg *gateway.CoreMessage, want string) {
	t.Helper()

	accepted := msg.GetConnectResult().GetAccepted()
	if accepted == nil || accepted.GetSubprotocol() != want {
		t.Errorf("got %v, want Accepted %q", msg, want)
	}
}

func wantClose(t *testing.T, msg *gateway.CoreMessage, connID string) {
	t.Helper()

	if msg.GetClose().GetCode() != normalClosure ||
		msg.GetConnectionId() != connID {
		t.Errorf("got %v, want Close 1000 for %s", msg, connID)
	}
}

func TestHandle_ConnectAcceptsKnownStation(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))

	msg := fix.next(t, gatewayA)
	wantAccepted(t, msg, ocpp16)

	if msg.GetStationId() != station || msg.GetConnectionId() != firstConn {
		t.Errorf("ConnectResult for %s/%s", msg.GetStationId(),
			msg.GetConnectionId())
	}

	fix.none(t)
	fix.wantMethods(t, opened+firstConn)

	want := Conn{
		StationID:      station,
		ConnectionID:   firstConn,
		GatewayID:      gatewayA,
		BootID:         bootID,
		Subprotocol:    ocpp16,
		PendingProfile: noProfile,
	}

	route, err := fix.server.Route(context.Background(), station)
	if err != nil || route != want {
		t.Errorf("Route: %v, %v; want %v", route, err, want)
	}
}

// OCPP-J 1.6 section 3.2: the CSMS answers 404 to an unknown identity.
func TestHandle_ConnectRefusesUnknownStation(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.handle(t, connectMsg("CS999", firstConn, gatewayA, ocpp16))

	refused := fix.next(t, gatewayA).GetConnectResult().GetRefused()
	if refused.GetHttpStatus() != statusNotFound {
		t.Errorf("got %v, want Refused 404", refused)
	}

	fix.wantMethods(t)
}

// A station in the registry gets 404 too, when the version it uses does not
// allow its identity (OCPP 2.0.1 Part 4, sections 3.1.1 and 3.2).
func TestHandle_ConnectRefusesForbiddenIdentity(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.engine.forbidden = station
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))

	refused := fix.next(t, gatewayA).GetConnectResult().GetRefused()
	if refused.GetHttpStatus() != statusNotFound {
		t.Errorf("got %v, want Refused 404", refused)
	}

	fix.wantMethods(t)
}

// protected is a station on security profile 2 with the password
// "0123456789ABCDEF", and its Authorization header.
func protected(t *testing.T) (registry.Station, string) {
	t.Helper()

	key, err := ocppsecurity.ParseAuthorizationKey(
		"30313233343536373839414243444546",
	)
	if err != nil {
		t.Fatalf("ParseAuthorizationKey: %v", err)
	}

	hash, err := key.Hash()
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}

	return registry.New(secured).
			SetProfile(ocppsecurity.ProfileTLSBasic).SetKey(hash),
		"Basic Q1MwMDk6MDEyMzQ1Njc4OUFCQ0RFRg=="
}

func secureConnect(header string, secure bool) *gateway.GatewayMessage {
	msg := connectMsg(secured, firstConn, gatewayA, ocpp16)
	msg.GetConnect().Authorization = header
	msg.GetConnect().Tls = secure

	return msg
}

// Security Whitepaper A00.FR.002 and A00.FR.207: the CSMS rejects a station
// with a wrong password or another security profile.
func TestHandle_ConnectChecksCredentials(t *testing.T) {
	t.Parallel()

	added, header := protected(t)

	tests := map[string]struct {
		connect *gateway.GatewayMessage
		status  uint32
	}{
		"right":       {secureConnect(header, true), noStatus},
		"no password": {secureConnect("", true), statusUnauthorized},
		"no TLS":      {secureConnect(header, false), statusUnauthorized},
		"wrong password": {
			secureConnect(header+"AAAA", true),
			statusUnauthorized,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fix := newFixture(t)
			fix.add(t, added)
			fix.handle(t, test.connect)

			wantResult(t, fix.next(t, gatewayA), test.status)
		})
	}
}

// wantResult checks that the station may connect, or that it is refused with
// the HTTP status.
func wantResult(t *testing.T, got *gateway.CoreMessage, status uint32) {
	t.Helper()

	result := got.GetConnectResult()
	accepted := result.GetAccepted() != nil

	if result.GetRefused().GetHttpStatus() != status ||
		accepted != (status == noStatus) {
		t.Errorf("got %v, want status %d", got, status)
	}
}

// certificateOf returns a certificate, in DER, with serialNumber as its
// commonName.
func certificateOf(t *testing.T, serialNumber string) []byte {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}

	template := new(x509.Certificate)
	template.SerialNumber = new(big.Int)
	template.Subject = pkix.Name{ //nolint:exhaustruct_v5 // CN and O
		CommonName: serialNumber, Organization: []string{organization},
	}

	encoded, err := x509.CreateCertificate(
		rand.Reader, template, template, key.Public(), key,
	)
	if err != nil {
		t.Fatalf("CreateCertificate: %v", err)
	}

	return encoded
}

// In security profile 3 the first certificate of the chain must belong to
// the station (Security Whitepaper, A00.FR.404, A00.FR.405 and A00.FR.407).
func TestHandle_ConnectChecksCertificate(t *testing.T) {
	t.Parallel()

	right := certificateOf(t, serialNumber)
	other := certificateOf(t, "SN-0002")

	tests := map[string]struct {
		chain  [][]byte
		status uint32
	}{
		"right":         {[][]byte{right, other}, noStatus},
		"other station": {[][]byte{other, right}, statusUnauthorized},
		"none":          {nil, statusUnauthorized},
		"broken":        {[][]byte{[]byte("x")}, statusUnauthorized},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fix := newFixture(t)
			fix.add(t, registry.New(secured).
				SetProfile(ocppsecurity.ProfileTLSClientCertificate).
				SetCertificateSubject(ocppsecurity.StationSubject{
					SerialNumber:     serialNumber,
					OrganizationName: organization,
				}))

			msg := secureConnect("", true)
			msg.GetConnect().ClientCertificates = test.chain
			fix.handle(t, msg)

			wantResult(t, fix.next(t, gatewayA), test.status)
		})
	}
}

// A connection records its subprotocol and the new profile that the station
// uses (Security Whitepaper, use case A05).
func TestHandle_ConnectRecordsStation(t *testing.T) {
	t.Parallel()

	added, header := protected(t)
	fix := newFixture(t)
	fix.add(t, added.SetProfile(ocppsecurity.ProfileBasic).
		ProposeProfile(registry.Call{
			MessageID: "change-1", Action: "ChangeConfiguration",
		}, "", ocppsecurity.ProfileTLSBasic))
	fix.handle(t, secureConnect(header, true))

	got, err := fix.registry.Station(context.Background(), secured)

	want := added
	want.Subprotocol = ocpp16

	if err != nil || !got.Equal(want) {
		t.Errorf("station = %+v, %v; want %+v", got, err, want)
	}
}

// The OCPP version can refuse a station without security. The station opens no
// connection, and the registry does not note one.
func TestConnect_ProfileNotAllowed(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.engine.secure = true
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))

	got := fix.next(t, gatewayA).GetConnectResult().GetRefused()
	if got.GetHttpStatus() != statusUnauthorized {
		t.Errorf("refused = %v, want status %d", got, statusUnauthorized)
	}

	fix.wantMethods(t)

	stored, err := fix.registry.Station(t.Context(), station)
	if err != nil || stored.Subprotocol != "" {
		t.Errorf("station = %+v, %v; want no connection", stored, err)
	}
}

// Remove closes the socket, ends the session and deletes the station. What
// its old socket still sends reaches no engine.
func TestRemove(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))
	fix.next(t, gatewayA)

	stop := fix.run(t, fix.hub)

	err := fix.server.Remove(context.Background(), station)
	if err != nil {
		t.Fatal(err)
	}

	stop()

	wantClose(t, fix.next(t, gatewayA), firstConn)

	_, err = fix.registry.Station(context.Background(), station)
	if !errors.Is(err, registry.ErrUnknownStation) {
		t.Errorf("Station: %v, want ErrUnknownStation", err)
	}

	fix.server.Routes = new(MemoryRoutes) // the store deletes its record
	fix.handle(t, frameMsg(station, firstConn, gatewayA))

	got := fix.next(t, gatewayA)
	wantClose(t, got, firstConn)

	if reason := got.GetClose().GetReason(); reason != reasonRemoved {
		t.Errorf("reason = %q, want %q", reason, reasonRemoved)
	}

	fix.none(t)
	fix.handle(t, closedMsg(firstConn, gatewayA))
	fix.wantMethods(t, opened+firstConn, closed+firstConn)
}

// A station that was deleted and created again starts without a history. A late
// message of the old socket does not belong to it.
func TestRemove_createdAgain(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))
	fix.next(t, gatewayA)

	stop := fix.run(t, fix.hub)

	err := fix.server.Remove(t.Context(), station)
	if err != nil {
		t.Fatal(err)
	}

	stop()

	wantClose(t, fix.next(t, gatewayA), firstConn)

	fix.server.Routes = new(MemoryRoutes) // the store deletes its record
	fix.add(t, registry.New(station))
	fix.handle(t, frameMsg(station, firstConn, gatewayA))

	got := fix.next(t, gatewayA)
	wantClose(t, got, firstConn)

	if reason := got.GetClose().GetReason(); reason != reasonRemoved {
		t.Errorf("reason = %q, want %q", reason, reasonRemoved)
	}

	fix.none(t)
	fix.handle(t, closedMsg(firstConn, gatewayA))
	fix.wantMethods(t, opened+firstConn, closed+firstConn)
}

func TestRemove_offline(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)

	stop := fix.run(t, fix.hub)
	defer stop()

	err := fix.server.Remove(context.Background(), station)
	if err != nil {
		t.Errorf("Remove: %v", err)
	}

	err = fix.server.Remove(context.Background(), station)
	if !errors.Is(err, registry.ErrUnknownStation) {
		t.Errorf("second Remove: %v, want ErrUnknownStation", err)
	}
}

// OCPP-J 1.6 section 3.2: the station lists its subprotocols in order of
// preference; the server takes the first one it serves.
func TestHandle_ConnectPicksFirstServedSubprotocol(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		engines []string
		want    string
	}{
		{name: "only 1.6 served", engines: []string{ocpp16}, want: ocpp16},
		{
			name:    "both served",
			engines: []string{ocpp16, ocpp201},
			want:    ocpp201,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			fix := newFixture(t)
			for _, subprotocol := range test.engines {
				fix.server.Engines[subprotocol] = fix.engine
			}

			fix.handle(
				t,
				connectMsg(station, firstConn, gatewayA, ocpp201, ocpp16),
			)

			wantAccepted(t, fix.next(t, gatewayA), test.want)
		})
	}
}

// OCPP-J 1.6 section 3.2: with no agreed subprotocol the CSMS completes
// the handshake without the header and closes at once. The gateway closes
// on an empty subprotocol (docs/adr/0030 section 1).
func TestHandle_ConnectWithoutServedSubprotocol(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.handle(t, connectMsg(station, firstConn, gatewayA, "ocpp1.5"))

	wantAccepted(t, fix.next(t, gatewayA), "")
	fix.none(t)
	fix.wantMethods(t)

	_, err := fix.server.Route(context.Background(), station)
	if !errors.Is(err, ErrOffline) {
		t.Errorf("Route: %v, want ErrOffline", err)
	}
}

// ADR 0013: the newest connection wins; the core closes the older one and
// drops its late messages.
func TestHandle_NewestConnectionWins(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))
	fix.handle(t, connectMsg(station, newerConn, gatewayB, ocpp16))

	wantAccepted(t, fix.next(t, gatewayA), ocpp16)
	wantClose(t, fix.next(t, gatewayA), firstConn)
	wantAccepted(t, fix.next(t, gatewayB), ocpp16)

	fix.handle(t, frameMsg(station, firstConn, gatewayA))
	fix.handle(t, closedMsg(firstConn, gatewayA))
	fix.handle(t, frameMsg(station, newerConn, gatewayB))
	fix.handle(t, closedMsg(newerConn, gatewayB))

	fix.wantMethods(t,
		opened+firstConn,
		closed+firstConn,
		opened+newerConn,
		closed+firstConn,
		framed+newerConn,
		closed+newerConn,
	)
}

// ADR 0030 section 4: the newest connection is the latest Connect in
// queue order, whatever the time in its id, because gateway node clocks
// can differ. A Frame of a connection that is not the last one is dropped.
func TestHandle_LatestConnectWins(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.handle(t, connectMsg(station, newerConn, gatewayA, ocpp16))
	fix.handle(t, connectMsg(station, firstConn, gatewayB, ocpp16))
	fix.handle(t, frameMsg(station, newerConn, gatewayA))

	wantAccepted(t, fix.next(t, gatewayA), ocpp16)
	wantClose(t, fix.next(t, gatewayA), newerConn)
	wantAccepted(t, fix.next(t, gatewayB), ocpp16)
	fix.wantMethods(t, opened+newerConn, closed+newerConn,
		opened+firstConn, closed+newerConn)
}

// A Connect whose upgrade the gateway refused long ago leaves the open
// connection of the station alone.
func TestHandle_LateConnect(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		err    error
		connID string
		// version is the one of the open connection at the end.
		version string
		age     time.Duration
		want    []string
	}{
		"late": {
			errLate, newerConn, ocpp16, connectLimit,
			[]string{opened + firstConn},
		},
		"in time": {
			nil, newerConn, ocpp201, connectLimit - time.Millisecond, []string{
				opened + firstConn, closed + firstConn, opened + newerConn,
			},
		},
		"repeated": {
			nil, firstConn, ocpp201, connectLimit,
			[]string{opened + firstConn, opened + firstConn},
		},
		"no time in the id": {
			nil, "b1", ocpp201, connectLimit,
			[]string{opened + firstConn, closed + firstConn, opened + "b1"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fix := newFixture(t)
			fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))

			fix.server.Engines[ocpp201] = fix.engine
			fix.server.Now = func() time.Time {
				return time.UnixMilli(madeAt).Add(test.age)
			}

			err := fix.server.Handle(t.Context(),
				connectMsg(station, test.connID, gatewayA, ocpp201))
			if !errors.Is(err, test.err) {
				t.Errorf("Handle: %v, want %v", err, test.err)
			}

			fix.wantMethods(t, test.want...)

			fix.wantVersion(t, test.version)
		})
	}
}

// wantVersion checks the version of the station in the registry.
func (fix fixture) wantVersion(t *testing.T, want string) {
	t.Helper()

	got, err := fix.registry.Station(t.Context(), station)
	if err != nil || got.Subprotocol != want {
		t.Errorf("registry: %q, %v; want %q", got.Subprotocol, err, want)
	}
}

// Without an open connection, a late Connect opens one: the clock of the
// gateway can be wrong.
func TestHandle_LateConnectOfOfflineStation(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.server.Now = time.Now
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))
	wantAccepted(t, fix.next(t, gatewayA), ocpp16)
}

// A Connect of a connection that already closed keeps it closed.
func TestHandle_ConnectOfClosedConnection(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))
	fix.handle(t, closedMsg(firstConn, gatewayA))
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))

	wantAccepted(t, fix.next(t, gatewayA), ocpp16)
	wantClose(t, fix.next(t, gatewayA), firstConn)
	fix.wantMethods(t,
		opened+firstConn, closed+firstConn, closed+firstConn)
}

// The queue delivers at least once: a repeated Connect opens the
// connection again and answers again, so a failed Open is retried.
func TestHandle_RepeatedConnectRetriesOpen(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.engine.err = errBroken

	err := fix.server.Handle(
		context.Background(),
		connectMsg(station, firstConn, gatewayA, ocpp16),
	)
	if !errors.Is(err, errBroken) {
		t.Fatalf(wantBroken, err)
	}

	fix.none(t)

	fix.engine.err = nil
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))

	wantAccepted(t, fix.next(t, gatewayA), ocpp16)
	fix.wantMethods(t, opened+firstConn, opened+firstConn)
}

// The registry and the routes compare identities without regard to case.
func TestHandle_FrameReachesEngine(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))
	fix.handle(t, frameMsg("cs001", firstConn, gatewayA))

	last := fix.engine.calls[len(fix.engine.calls)-oneMessage]
	if last.method != "Frame" || last.data != heartbeat {
		t.Errorf("engine call %v, want Frame %s", last, heartbeat)
	}
}

// An engine that refuses the station ends the connection: the server closes
// the socket with 1008 and ends the session.
func TestHandle_FrameRefused(t *testing.T) {
	t.Parallel()

	const policyViolation = 1008

	fix := newFixture(t)
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))
	fix.next(t, gatewayA)
	fix.engine.frameErr = fmt.Errorf("serial number: %w", ErrRefused)
	fix.handle(t, frameMsg(station, firstConn, gatewayA))

	got := fix.next(t, gatewayA)
	if got.GetClose().GetCode() != policyViolation ||
		got.GetConnectionId() != firstConn {
		t.Errorf("got %v, want Close 1008 for %s", got, firstConn)
	}

	fix.wantMethods(
		t, opened+firstConn, framed+firstConn, closed+firstConn,
	)
}

// The Close of a refused station does not reach the queue. The Frame comes
// again, and the connection is still open, so the server closes it then.
func TestHandle_FrameRefusedAgain(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))
	fix.next(t, gatewayA)

	fix.engine.frameErr = ErrRefused
	fix.queue.publishErr = errBroken

	refused := frameMsg(station, firstConn, gatewayA)

	err := fix.server.Handle(t.Context(), refused)
	if !errors.Is(err, errBroken) {
		t.Fatalf(wantBroken, err)
	}

	fix.queue.publishErr = nil
	fix.handle(t, refused)

	if got := fix.next(t, gatewayA); got.GetClose() == nil {
		t.Errorf("got %v, want Close", got)
	}
}

// docs/adr/0030 section 4: the server rebuilds a connection it does not
// know from the message, for example after a core restart.
func TestHandle_FrameRebuildsRoute(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.connectedBefore(t)
	fix.handle(t, frameMsg(station, firstConn, gatewayA))

	fix.wantMethods(t, opened+firstConn, framed+firstConn)

	err := fix.server.Send(context.Background(), fix.engine.calls[first].conn,
		[]byte(heartbeat))
	if err != nil {
		t.Fatalf("Send: %v", err)
	}

	if got := fix.next(t, gatewayA).GetSend().GetData(); string(
		got,
	) != heartbeat {
		t.Errorf("Send %s, want %s", got, heartbeat)
	}
}

func TestHandle_FrameRebuildFailsOpen(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.connectedBefore(t)
	fix.engine.err = errBroken

	err := fix.server.Handle(
		context.Background(),
		frameMsg(station, firstConn, gatewayA),
	)
	if !errors.Is(err, errBroken) {
		t.Fatalf(wantBroken, err)
	}

	_, err = fix.server.Route(context.Background(), station)
	if !errors.Is(err, ErrOffline) {
		t.Errorf("Route: %v, want no route after a failed Open", err)
	}
}

func TestHandle_FrameOfUnservedSubprotocolDropped(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	msg := frameMsg(station, firstConn, gatewayA)
	msg.Subprotocol = ocpp201

	fix.handle(t, msg)
	fix.wantMethods(t)
}

// The socket of a connection that the core has closed can still be open, for
// example when the heartbeats of its node came too late. Its next frame closes
// it, and reaches no engine.
func TestHandle_FrameOfClosedConnection(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))
	fix.next(t, gatewayA)

	err := fix.hub.endGone(t.Context(), Node{
		ID: gatewayA, BootID: bootID, Age: NodeTimeout,
	})
	if err != nil {
		t.Fatalf("endGone: %v", err)
	}

	fix.handle(t, frameMsg(station, firstConn, gatewayA))
	wantClose(t, fix.next(t, gatewayA), firstConn)
	fix.wantMethods(t,
		opened+firstConn, closed+firstConn, closed+firstConn)
}

// The engine lost the session of an open connection: the server opens it again,
// so the frame counts.
func TestHandle_FrameWithoutSession(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))

	fix.engine.lost = true
	fix.handle(t, frameMsg(station, firstConn, gatewayA))

	fix.wantMethods(t, opened+firstConn,
		framed+firstConn, opened+firstConn, framed+firstConn)
}

// A core hangs with a frame, and another core ends the connection. The first
// one does not open it again (docs/adr/0043 section 1).
func TestHandle_LateFrame(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))
	fix.next(t, gatewayA)

	fix.engine.lost = true
	fix.engine.ended = func() {
		_, err := fix.server.Routes.Close(
			t.Context(), fix.engine.calls[first].conn,
		)
		if err != nil {
			t.Errorf("Close: %v", err)
		}
	}
	fix.handle(t, frameMsg(station, firstConn, gatewayA))

	wantClose(t, fix.next(t, gatewayA), firstConn)
	fix.wantMethods(t, opened+firstConn, framed+firstConn, closed+firstConn)
}

// The same, but the first core wakes up before the other one closes the route,
// or after it read the route. No session is left.
func TestHandle_LateFrameWhileEnding(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		// reads is how many times the late core reads the route before the
		// other core starts to end the connection.
		reads int
		want  []string
	}{
		"before the first read": {reads: oneRead, want: nil},
		"before the session starts": {
			reads: threeReads,
			want:  []string{opened + firstConn, closed + firstConn},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fix := newFixture(t)
			fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))

			fix.engine.lost = true
			fix.server.Routes = &endingRoutes{
				Routes: fix.server.Routes, left: test.reads, err: nil,
			}
			fix.handle(t, frameMsg(station, firstConn, gatewayA))

			fix.wantMethods(t, append(
				[]string{opened + firstConn, framed + firstConn}, test.want...,
			)...)
		})
	}
}

// The server marks the connection before it ends the session. So a late core
// that gets a frame in the middle of the end does not start the session again.
func TestHandle_LateFrameInsideEnd(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))

	fix.engine.closing = func() {
		fix.engine.closing = nil
		fix.engine.lost = true
		fix.handle(t, frameMsg(station, firstConn, gatewayA))
	}
	fix.handle(t, closedMsg(firstConn, gatewayA))

	fix.wantMethods(t, opened+firstConn, closed+firstConn, framed+firstConn)
}

// A core that hangs after it stored the connection of a Connect starts the
// session after another core ended it. No session is left.
func TestHandle_LateConnectWhileEnding(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.engine.opening = func() {
		err := fix.server.Routes.End(
			context.Background(), fix.engine.calls[first].conn,
		)
		if err != nil {
			t.Errorf("End: %v", err)
		}
	}
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))

	fix.wantMethods(t, opened+firstConn, closed+firstConn)
}

// The late core started the session, and then a fault hides that the other core
// ended the connection. The queue delivers the message again, and that ends the
// session.
func TestHandle_LateConnectAfterFault(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	routes := fix.server.Routes
	fix.server.Routes = &endingRoutes{
		Routes: routes, left: twoReads, err: errBroken,
	}
	connect := connectMsg(station, firstConn, gatewayA, ocpp16)

	err := fix.server.Handle(t.Context(), connect)
	if !errors.Is(err, errBroken) {
		t.Fatalf("got %v, want the fault of the store", err)
	}

	link, err := routes.Link(t.Context(), station)
	if err != nil {
		t.Fatal(err)
	}

	_, err = routes.Close(t.Context(), link.Conn)
	if err != nil {
		t.Fatal(err)
	}

	fix.handle(t, connect)
	wantClose(t, fix.next(t, gatewayA), firstConn)
	fix.wantMethods(t, opened+firstConn, closed+firstConn)
}

// endingRoutes is a store in which another core starts to end the connection
// after left reads. The last of them gives err.
type endingRoutes struct {
	Routes

	left int
	err  error
}

func (r *endingRoutes) Link(
	ctx context.Context, stationID string,
) (Link, error) {
	link, err := r.Routes.Link(ctx, stationID)
	r.left--

	if r.left == noReads {
		err = errors.Join(err, r.err, r.End(ctx, link.Conn))
	}

	return link, err
}

// How many reads of the route are left. The late core reads it once for the
// first try of the frame, once for the second, and then before and after it
// starts the session. A late Connect reads it before it stores the connection,
// and after it starts the session.
const (
	noReads    = 0
	oneRead    = 1
	twoReads   = 2
	threeReads = 3
)

// An end that fails in the engine leaves the connection open, so that the
// message that comes again ends it.
func TestHandle_ClosedAgainAfterFault(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))

	fix.engine.err = errBroken

	err := fix.hub.Handle(t.Context(), closedMsg(firstConn, gatewayA))
	if !errors.Is(err, errBroken) {
		t.Fatalf("Handle: %v, want the fault of the engine", err)
	}

	fix.engine.err = nil
	fix.handle(t, closedMsg(firstConn, gatewayA))
	fix.wantMethods(t,
		opened+firstConn, closed+firstConn, closed+firstConn)

	last, err := fix.server.Routes.Link(t.Context(), station)
	if err != nil || last.Open {
		t.Errorf("Link: %+v, %v; want a closed connection", last, err)
	}
}

func TestHandle_Closed(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))
	fix.handle(t, closedMsg(firstConn, gatewayA))

	// A late Frame of the closed connection does not open it again
	// (docs/adr/0030 section 4).
	fix.handle(t, frameMsg(station, firstConn, gatewayA))
	fix.handle(t, closedMsg(firstConn, gatewayA))

	fix.wantMethods(t,
		opened+firstConn, closed+firstConn, closed+firstConn)

	conn := fix.engine.calls[first].conn

	err := fix.server.Send(context.Background(), conn, []byte(heartbeat))
	if !errors.Is(err, ErrOffline) {
		t.Errorf("Send after Closed: %v, want ErrOffline", err)
	}
}

// The engine learns how each connection closed.
func TestHandle_Closure(t *testing.T) {
	t.Parallel()

	const (
		messageTooBig = 1009
		beyondUint16  = 1 << 16
	)

	closedWith := func(connID string, code uint32) *gateway.GatewayMessage {
		msg := closedMsg(connID, gatewayA)
		msg.Body = &gateway.GatewayMessage_Closed{Closed: &gateway.Closed{
			Code: code, Reason: "bye",
		}}

		return msg
	}

	for name, test := range map[string]struct {
		closing *gateway.GatewayMessage
		want    string
	}{
		"by the station": {
			closing: closedWith(firstConn, messageTooBig), want: "1009 bye",
		},
		"without a close code": {
			closing: closedWith(firstConn, beyondUint16), want: "1006 bye",
		},
		"replaced": {
			closing: connectMsg(station, newerConn, gatewayA, ocpp16),
			want:    "1000 replaced by a newer connection",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fix := newFixture(t)
			fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))
			fix.handle(t, test.closing)

			if got := fix.engine.calls[second].data; got != test.want {
				t.Errorf("Closed with %q, want %q", got, test.want)
			}
		})
	}
}

// A Closed that the engine fails to apply is delivered again, and then
// reaches the engine again.
func TestHandle_ClosedAfterEngineFailure(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))

	fix.engine.err = errBroken

	err := fix.server.Handle(t.Context(), closedMsg(firstConn, gatewayA))
	if !errors.Is(err, errBroken) {
		t.Fatalf("Handle: %v, want errBroken", err)
	}

	fix.engine.err = nil
	fix.handle(t, closedMsg(firstConn, gatewayA))

	fix.wantMethods(t, opened+firstConn, closed+firstConn, closed+firstConn)
}

// A Closed of a connection the server does not know still reaches the
// engine, which may hold its session after a core restart.
func TestHandle_ClosedWithoutRoute(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.connectedBefore(t)
	fix.handle(t, closedMsg(firstConn, gatewayA))

	fix.wantMethods(t, closed+firstConn)
}

func TestSend_ToReplacedConnection(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))
	fix.handle(t, connectMsg(station, newerConn, gatewayA, ocpp16))

	err := fix.server.Send(
		context.Background(),
		fix.engine.calls[first].conn,
		[]byte(heartbeat),
	)
	if !errors.Is(err, ErrOffline) {
		t.Errorf("Send to a replaced connection: %v, want ErrOffline", err)
	}
}

// docs/adr/0030 section 5: a gateway node with no heartbeat for 30
// seconds is gone; a new boot id ends the connections older than it.
func TestCheckNodes(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.add(t, registry.New(otherOpen))
	fix.add(t, registry.New(elsewhere))
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))
	fix.handle(t, connectMsg(otherOpen, newerConn, gatewayA, ocpp16))
	fix.handle(t, connectMsg(elsewhere, firstConn, gatewayB, ocpp16))

	beatOf(t, fix, gatewayA, bootID)

	err := fix.hub.CheckNodes(context.Background())
	if err != nil {
		t.Fatalf("CheckNodes: %v", err)
	}

	for stationID, online := range map[string]bool{
		station: false, otherOpen: true, elsewhere: true,
	} {
		_, err = fix.server.Route(context.Background(), stationID)
		if errors.Is(err, ErrOffline) == online {
			t.Errorf("%s: Route %v, want online %v", stationID, err, online)
		}
	}
}

func TestEndGone(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))

	err := fix.hub.endGone(context.Background(), Node{
		ID: gatewayA, BootID: bootID, Age: NodeTimeout,
	})
	if err != nil {
		t.Fatalf("endGone: %v", err)
	}

	fix.wantMethods(t, opened+firstConn, closed+firstConn)

	fix.nodes.forgetErr = errBroken

	err = fix.hub.endGone(context.Background(), Node{
		ID: gatewayA, BootID: bootID, Age: NodeTimeout,
	})
	if !errors.Is(err, errBroken) {
		t.Errorf("endGone: %v, want the Forget error", err)
	}
}

func beatOf(t *testing.T, fix fixture, node, boot string) {
	t.Helper()

	err := fix.nodes.Beat(context.Background(), node, boot)
	if err != nil {
		t.Fatalf("Beat: %v", err)
	}
}

func TestCheckNodes_StoreFails(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.nodes.nodesErr = errBroken

	err := fix.hub.CheckNodes(context.Background())
	if !errors.Is(err, errBroken) {
		t.Errorf("CheckNodes: %v, want errBroken", err)
	}
}

func withoutBoot() *gateway.GatewayMessage {
	msg := frameMsg(station, firstConn, gatewayA)
	msg.BootId = ""

	return msg
}

func TestHandle_BadMessage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		msg  *gateway.GatewayMessage
	}{
		{name: "no station id", msg: frameMsg("", firstConn, gatewayA)},
		{name: "no connection id", msg: frameMsg(station, "", gatewayA)},
		{name: "no gateway id", msg: frameMsg(station, firstConn, "")},
		{name: "no boot id", msg: withoutBoot()},
		{name: "no body", msg: envelope(station, firstConn, gatewayA)},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			fix := newFixture(t)

			err := fix.server.Handle(context.Background(), test.msg)
			if !errors.Is(err, ErrBadMessage) {
				t.Errorf("Handle: %v, want ErrBadMessage", err)
			}
		})
	}
}

func TestHandle_Errors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		prepare func(fix fixture)
		msgs    []*gateway.GatewayMessage
	}{
		{
			name:    "publish fails",
			prepare: func(fix fixture) { fix.queue.publishErr = errBroken },
			msgs: []*gateway.GatewayMessage{
				connectMsg(station, firstConn, gatewayA, ocpp16),
			},
		},
		{
			name:    "frame fails",
			prepare: func(fixture) {},
			msgs: []*gateway.GatewayMessage{
				connectMsg(station, firstConn, gatewayA, ocpp16),
				frameMsg(station, firstConn, gatewayA),
			},
		},
		{
			name:    "closed fails",
			prepare: func(fixture) {},
			msgs: []*gateway.GatewayMessage{
				connectMsg(station, firstConn, gatewayA, ocpp16),
				closedMsg(firstConn, gatewayA),
			},
		},
		{
			name:    "close of replaced connection fails",
			prepare: func(fixture) {},
			msgs: []*gateway.GatewayMessage{
				connectMsg(station, firstConn, gatewayA, ocpp16),
				connectMsg(station, newerConn, gatewayA, ocpp16),
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			wantLastFails(t, test.prepare, test.msgs)
		})
	}
}

// brokenRegistry is a registry that cannot find a station.
type brokenRegistry struct {
	registry.Store
}

func (brokenRegistry) Station(
	context.Context, string,
) (registry.Station, error) {
	return registry.Station{}, errBroken
}

// A fault of the registry is no answer to the station: the Connect comes again.
func TestHandle_RegistryFails(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.server.Registry = brokenRegistry{Store: fix.registry}

	err := fix.server.Handle(
		t.Context(), connectMsg(station, firstConn, gatewayA, ocpp16),
	)
	if !errors.Is(err, errBroken) {
		t.Errorf(wantBroken, err)
	}

	fix.none(t)
}

// wantLastFails handles msgs on a new fixture that prepare changed, and
// checks that the last message fails with errBroken once the engine
// fails.
func wantLastFails(
	t *testing.T,
	prepare func(fix fixture),
	msgs []*gateway.GatewayMessage,
) {
	t.Helper()

	fix := newFixture(t)
	prepare(fix)

	last := len(msgs) - oneMessage
	for _, msg := range msgs[:last] {
		fix.handle(t, msg)
	}

	fix.engine.err = errBroken

	err := fix.server.Handle(context.Background(), msgs[last])
	if !errors.Is(err, errBroken) {
		t.Errorf(wantBroken, err)
	}
}

func TestHandle_CanceledContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	for _, msg := range []*gateway.GatewayMessage{
		connectMsg(station, firstConn, gatewayA, ocpp16),
		frameMsg(station, firstConn, gatewayA),
		closedMsg(firstConn, gatewayA),
	} {
		fix := newFixture(t)

		err := fix.server.Handle(ctx, msg)
		if !errors.Is(err, context.Canceled) {
			t.Errorf("Handle %T: %v, want context.Canceled", msg.GetBody(), err)
		}
	}
}

// publishTo puts gateway messages on the queue as the gateway node would.
func publishTo(t *testing.T, fix fixture, msgs ...*gateway.GatewayMessage) {
	t.Helper()

	for _, msg := range msgs {
		body, err := proto.Marshal(&gateway.CoreInput{
			Body: &gateway.CoreInput_GatewayMessage{GatewayMessage: msg},
		})
		if err != nil {
			t.Fatalf("encode: %v", err)
		}

		publishBody(t, fix, body)
	}
}

// publishBody puts body on the queue as a message of the station.
func publishBody(t *testing.T, fix fixture, body []byte) {
	t.Helper()

	err := fix.queue.Publish(
		context.Background(), gateway.CoreDestination, ocppqueue.Message{
			Key:  gateway.StationKey(gateway.DefaultOperator, station),
			Body: body,
		},
	)
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
}

// Run acknowledges handled and bad messages, and releases a message whose
// handling failed, so the queue delivers it again.
func TestRun(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.engine.err = errBroken

	publishBody(t, fix, []byte("not a message"))
	publishTo(t, fix, connectMsg(station, firstConn, gatewayA, ocpp16))

	ctx, cancel := context.WithCancel(context.Background())
	reported := make(chan error, reports)
	done := make(chan error)

	go func() { done <- fix.hub.Run(ctx, reportTo(reported)) }()

	err := <-reported
	if !errors.Is(err, ErrBadMessage) {
		t.Errorf("first report %v, want ErrBadMessage", err)
	}

	// The Connect fails in the engine and comes back until it works.
	err = <-reported
	if !errors.Is(err, errBroken) {
		t.Errorf("second report %v, want errBroken", err)
	}

	cancel()

	err = <-done
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Run: %v, want context.Canceled", err)
	}
}

// Run waits longer after each failure in a row, so a lasting fault does not
// keep the receivers busy.
func TestRun_pauses(t *testing.T) {
	t.Parallel()
	synctest.Test(t, checkPauses)
}

func checkPauses(t *testing.T) {
	t.Helper()

	// Run tries at once, and after 50, 150 and 350 ms.
	const want = 4

	fix := newFixture(t)
	fix.engine.err = errBroken
	publishTo(t, fix, connectMsg(station, firstConn, gatewayA, ocpp16))

	ctx, cancel := context.WithTimeout(t.Context(), longest/reports)
	defer cancel()

	_ = fix.hub.Run(ctx, nil)

	if got := len(fix.methods()); got != want {
		t.Errorf("handled %d times, want %d", got, want)
	}

	// The message is back on the queue.
	fix.engine.err = nil
	fix.wantTaken(t, oneMessage)
}

// Run finishes the message in work after its context ended, for a while.
func TestRun_finishes(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	started, finish := make(chan struct{}), make(chan struct{})

	fix.server.Work = func(
		ctx context.Context, _ string, _ []byte,
	) error {
		close(started)
		<-finish

		return ctx.Err()
	}

	err := fix.server.Post(t.Context(), station, nil)
	if err != nil {
		t.Fatalf("Post: %v", err)
	}

	reported, ended := make(chan error, reports), make(chan error, reports)

	go func() { ended <- fix.hub.Run(ctx, reportTo(reported)) }()

	<-started
	cancel()
	close(finish)

	err = <-ended
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Run: %v, want context.Canceled", err)
	}

	select {
	case err = <-reported:
		t.Errorf("report %v, want none", err)
	default:
	}

	fix.nothingWaits(t)
}

// reportTo returns a report function for Run that puts each error on
// reported, and drops it when reported is full.
func reportTo(
	reported chan<- error,
) func(context.Context, Failure) {
	return func(_ context.Context, failure Failure) {
		select {
		case reported <- failure.Err:
		default:
		}
	}
}

// The time of receipt of a frame is when the gateway read it (OCPP 1.6
// section 6.47), or when the core took it when the gateway gave none.
func TestHandle_FrameReceivedAt(t *testing.T) {
	t.Parallel()

	read := time.Unix(readUnix, noMessages).UTC()
	taken := read.Add(time.Minute)

	fix := newFixture(t)
	fix.server.Now = func() time.Time { return taken }
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))

	stamped := frameMsg(station, firstConn, gatewayA)
	stamped.GetFrame().ReceivedAt = timestamppb.New(read)

	fix.handle(t, stamped)
	fix.handle(t, frameMsg(station, firstConn, gatewayA))

	got := []time.Time{
		fix.engine.calls[second].receivedAt,
		fix.engine.calls[third].receivedAt,
	}
	if !got[first].Equal(read) || !got[second].Equal(taken) {
		t.Errorf("frames received at %v, want %v then %v", got, read, taken)
	}
}

// racingRegistry raises the security profile of a station between the check of
// a Connect and its record, as another connection of the station does.
type racingRegistry struct {
	registry.Store
}

func (r racingRegistry) Update(
	ctx context.Context,
	stationID string,
	change func(registry.Station) registry.Station,
) error {
	err := r.Store.Update(ctx, stationID,
		func(station registry.Station) registry.Station {
			station.SecurityProfile = ocppsecurity.ProfileTLSBasic

			return station
		},
	)
	if err != nil {
		return err //nolint:wrapcheck // the fake gives the error on.
	}

	//nolint:wrapcheck // the fake gives the error on.
	return r.Store.Update(ctx, stationID, change)
}

// "The CSMS SHALL NOT allow the Charging Station to connect with a lower
// security profile anymore" (A05.FR.07).
func TestHandle_ConnectAfterHigherProfile(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.server.Registry = racingRegistry{Store: fix.registry}
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))

	refused := fix.next(t, gatewayA).GetConnectResult().GetRefused()
	if refused.GetHttpStatus() != statusUnauthorized {
		t.Errorf("got %v, want Refused 401", refused)
	}
}
