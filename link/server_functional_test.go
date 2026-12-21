//go:build !unit && !integration

package link

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/evcorehq/ocpp/registry"
	"github.com/evcorehq/ocppapi/gateway"
)

const (
	ocpp16    = "ocpp1.6"
	ocpp201   = "ocpp2.0.1"
	station   = "CS001"
	gatewayA  = "gateway-a"
	gatewayB  = "gateway-b"
	firstConn = "conn-1"
	newerConn = "conn-2"
)

// heartbeat is a CALL in the layout of OCPP-J 1.6 section 4.2.1. The
// server passes it on unread.
const heartbeat = `[2,"19223201","Heartbeat",{}]`

// Counts of published messages, and the close code of the gateway.
const (
	noMessages    = 0
	oneMessage    = 1
	twoMessages   = 2
	threeMessages = 3
	normalClosure = 1000
)

// Positions of published messages.
const (
	first  = 0
	second = 1
	third  = 2
)

// Engine methods, as fixture.methods names them.
const (
	opened = "Open "
	closed = "Closed "
)

var errBroken = errors.New("broken")

// published is one message the server put on the queue.
type published struct {
	gatewayID string
	msg       *gateway.CoreMessage
}

// fakeQueue records what the server publishes and hands it the messages
// of in, then errBroken.
type fakeQueue struct {
	in         chan *gateway.GatewayMessage
	out        []published
	publishErr error
}

func (q *fakeQueue) Receive(context.Context) (*gateway.GatewayMessage, error) {
	msg, ok := <-q.in
	if !ok {
		return nil, errBroken
	}

	return msg, nil
}

func (q *fakeQueue) Publish(
	_ context.Context,
	gatewayID string,
	msg *gateway.CoreMessage,
) error {
	if q.publishErr != nil {
		return q.publishErr
	}

	q.out = append(q.out, published{gatewayID: gatewayID, msg: msg})

	return nil
}

// call is one call the server made on an engine.
type call struct {
	method string
	conn   Conn
	data   string
}

// fakeEngine records the calls of the server.
type fakeEngine struct {
	calls []call
	err   error
}

func (e *fakeEngine) Open(_ context.Context, conn Conn) error {
	e.calls = append(e.calls, call{method: "Open", conn: conn, data: ""})

	return e.err
}

func (e *fakeEngine) Frame(_ context.Context, conn Conn, data []byte) error {
	e.calls = append(
		e.calls,
		call{method: "Frame", conn: conn, data: string(data)},
	)

	return e.err
}

func (e *fakeEngine) Closed(_ context.Context, conn Conn) error {
	e.calls = append(e.calls, call{method: "Closed", conn: conn, data: ""})

	return e.err
}

type fixture struct {
	server   *Server
	queue    *fakeQueue
	engine   *fakeEngine
	registry *registry.Memory
}

// newFixture returns a server with one 1.6 engine and the station CS001
// in the registry.
func newFixture(t *testing.T) fixture {
	t.Helper()

	fix := fixture{
		server:   nil,
		queue:    &fakeQueue{in: nil, out: nil, publishErr: nil},
		engine:   &fakeEngine{calls: nil, err: nil},
		registry: &registry.Memory{},
	}

	err := fix.registry.Save(context.Background(), registry.Station{
		Identity: station, Subprotocol: "", SecurityProfile: noSecurityProfile,
	})
	if err != nil {
		t.Fatalf("registry: %v", err)
	}

	fix.server = &Server{
		Queue:        fix.queue,
		Registry:     fix.registry,
		Routes:       new(MemoryRoutes),
		Engines:      map[string]Engine{ocpp16: fix.engine},
		AdmitUnknown: false,
	}

	return fix
}

func connectMsg(
	stationID, connID, gatewayID string,
	subprotocols ...string,
) *gateway.GatewayMessage {
	return &gateway.GatewayMessage{
		StationId:    stationID,
		ConnectionId: connID,
		Body: &gateway.GatewayMessage_Connect{Connect: &gateway.Connect{
			GatewayId:          gatewayID,
			Subprotocols:       subprotocols,
			Tls:                false,
			ClientCertificates: nil,
			Authorization:      "",
		}},
	}
}

func frameMsg(stationID, connID string, data []byte) *gateway.GatewayMessage {
	return &gateway.GatewayMessage{
		StationId:    stationID,
		ConnectionId: connID,
		Body: &gateway.GatewayMessage_Frame{
			Frame: &gateway.Frame{Data: data},
		},
	}
}

func closedMsg(stationID, connID string) *gateway.GatewayMessage {
	return &gateway.GatewayMessage{
		StationId:    stationID,
		ConnectionId: connID,
		Body: &gateway.GatewayMessage_Closed{Closed: &gateway.Closed{
			Code: normalClosure, Reason: "",
		}},
	}
}

func (fix fixture) handle(t *testing.T, msg *gateway.GatewayMessage) {
	t.Helper()

	err := fix.server.Handle(context.Background(), msg)
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
}

func (fix fixture) methods() []string {
	methods := make([]string, noMessages, len(fix.engine.calls))
	for _, c := range fix.engine.calls {
		methods = append(methods, c.method+" "+c.conn.ConnectionID)
	}

	return methods
}

// wantAccepted checks that out is a ConnectResult Accepted with the
// subprotocol, for connID on gatewayID.
func wantAccepted(
	t *testing.T,
	out published,
	gatewayID, connID, subprotocol string,
) {
	t.Helper()

	accepted := out.msg.GetConnectResult().GetAccepted()

	switch {
	case accepted == nil:
		t.Fatalf("published %v, want ConnectResult Accepted", out.msg)
	case out.gatewayID != gatewayID || out.msg.GetConnectionId() != connID:
		t.Errorf("published to %s/%s, want %s/%s",
			out.gatewayID, out.msg.GetConnectionId(), gatewayID, connID)
	case accepted.GetSubprotocol() != subprotocol:
		t.Errorf(
			"subprotocol %q, want %q",
			accepted.GetSubprotocol(),
			subprotocol,
		)
	default:
		// The ConnectResult is the one wanted.
	}
}

func wantClose(
	t *testing.T,
	out published,
	gatewayID, connID string,
	code uint32,
) {
	t.Helper()

	closeMsg := out.msg.GetClose()

	switch {
	case closeMsg == nil:
		t.Fatalf("published %v, want Close", out.msg)
	case out.gatewayID != gatewayID || out.msg.GetConnectionId() != connID:
		t.Errorf("Close to %s/%s, want %s/%s",
			out.gatewayID, out.msg.GetConnectionId(), gatewayID, connID)
	case closeMsg.GetCode() != code:
		t.Errorf("close code %d, want %d", closeMsg.GetCode(), code)
	default:
		// The Close is the one wanted.
	}
}

func TestHandle_ConnectAcceptsKnownStation(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))

	if len(fix.queue.out) != oneMessage {
		t.Fatalf("published %d messages, want 1", len(fix.queue.out))
	}

	wantAccepted(t, fix.queue.out[first], gatewayA, firstConn, ocpp16)

	want := Conn{
		StationID:    station,
		ConnectionID: firstConn,
		GatewayID:    gatewayA,
		Subprotocol:  ocpp16,
	}
	if len(fix.engine.calls) != oneMessage ||
		fix.engine.calls[first] != (call{
			method: "Open", conn: want, data: "",
		}) {
		t.Errorf("engine calls %v, want Open %v", fix.engine.calls, want)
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

	if len(fix.queue.out) != oneMessage {
		t.Fatalf("published %d messages, want 1", len(fix.queue.out))
	}

	refused := fix.queue.out[first].msg.GetConnectResult().GetRefused()
	if refused == nil || refused.GetHttpStatus() != statusNotFound {
		t.Errorf("published %v, want Refused 404", fix.queue.out[first].msg)
	}

	if len(fix.engine.calls) != noMessages {
		t.Errorf("engine calls %v, want none", fix.engine.calls)
	}
}

func TestHandle_ConnectAdmitsUnknownStation(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.server.AdmitUnknown = true
	fix.handle(t, connectMsg("CS999", firstConn, gatewayA, ocpp16))

	wantAccepted(t, fix.queue.out[first], gatewayA, firstConn, ocpp16)

	_, err := fix.registry.Station(context.Background(), "cs999")
	if err != nil {
		t.Errorf("registry: %v, want the station added", err)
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

			wantAccepted(
				t,
				fix.queue.out[first],
				gatewayA,
				firstConn,
				test.want,
			)
		})
	}
}

// OCPP-J 1.6 section 3.2: with no agreed subprotocol the CSMS completes
// the handshake without the header and closes the connection at once.
func TestHandle_ConnectWithoutServedSubprotocol(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.handle(t, connectMsg(station, firstConn, gatewayA, "ocpp1.5"))

	if len(fix.queue.out) != twoMessages {
		t.Fatalf("published %d messages, want 2", len(fix.queue.out))
	}

	wantAccepted(t, fix.queue.out[first], gatewayA, firstConn, "")
	wantClose(t, fix.queue.out[second], gatewayA, firstConn, closeProtocolError)

	_, err := fix.server.Route(context.Background(), station)
	if !errors.Is(err, ErrOffline) {
		t.Errorf("Route: %v, want ErrOffline", err)
	}
}

// ADR 0013: the newest connection wins; the core closes the older one.
func TestHandle_NewestConnectionWins(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))
	fix.handle(t, connectMsg(station, newerConn, gatewayB, ocpp16))

	if len(fix.queue.out) != threeMessages {
		t.Fatalf("published %d messages, want 3", len(fix.queue.out))
	}

	wantClose(t, fix.queue.out[second], gatewayA, firstConn, closeNormal)
	wantAccepted(t, fix.queue.out[third], gatewayB, newerConn, ocpp16)

	want := []string{
		opened + firstConn,
		closed + firstConn,
		opened + newerConn,
	}
	if got := fix.methods(); !slices.Equal(got, want) {
		t.Errorf("engine calls %v, want %v", got, want)
	}

	// A late Frame and Closed of the older connection are dropped.
	fix.handle(t, frameMsg(station, firstConn, []byte(heartbeat)))
	fix.handle(t, closedMsg(station, firstConn))

	if got := fix.methods(); !slices.Equal(got, want) {
		t.Errorf("engine calls after late messages %v, want %v", got, want)
	}

	// The newer connection goes on.
	fix.handle(t, frameMsg(station, newerConn, []byte(heartbeat)))
	fix.handle(t, closedMsg(station, newerConn))

	want = []string{
		opened + firstConn,
		closed + firstConn,
		opened + newerConn,
		"Frame " + newerConn,
		closed + newerConn,
	}
	if got := fix.methods(); !slices.Equal(got, want) {
		t.Errorf("engine calls of the newer connection %v, want %v", got, want)
	}
}

// The queue delivers at least once: a repeated Connect answers again and
// opens the session once.
func TestHandle_RepeatedConnect(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))

	if len(fix.queue.out) != twoMessages {
		t.Fatalf("published %d messages, want 2", len(fix.queue.out))
	}

	wantAccepted(t, fix.queue.out[second], gatewayA, firstConn, ocpp16)

	if got := fix.methods(); !slices.Equal(got, []string{opened + firstConn}) {
		t.Errorf("engine calls %v, want one Open", got)
	}
}

// The registry and the routes compare identities without regard to case.
func TestHandle_FrameReachesEngine(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))
	fix.handle(t, frameMsg("cs001", firstConn, []byte(heartbeat)))

	last := fix.engine.calls[len(fix.engine.calls)-oneMessage]
	if last.method != "Frame" || last.data != string([]byte(heartbeat)) ||
		last.conn.StationID != station {
		t.Errorf("engine call %v, want Frame %s on CS001", last, heartbeat)
	}
}

func TestHandle_FrameOfUnknownConnectionDropped(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.handle(t, frameMsg(station, firstConn, []byte(heartbeat)))

	if len(fix.engine.calls) != noMessages || len(fix.queue.out) != noMessages {
		t.Errorf(
			"engine calls %v, published %v; want none",
			fix.engine.calls,
			fix.queue.out,
		)
	}
}

func TestHandle_Closed(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))
	fix.handle(t, closedMsg(station, firstConn))
	fix.handle(t, closedMsg("cs001", firstConn))

	want := []string{opened + firstConn, closed + firstConn}
	if got := fix.methods(); !slices.Equal(got, want) {
		t.Errorf("engine calls %v, want %v", got, want)
	}

	conn := Conn{
		StationID:    station,
		ConnectionID: firstConn,
		GatewayID:    gatewayA,
		Subprotocol:  ocpp16,
	}

	err := fix.server.Send(context.Background(), conn, []byte(heartbeat))
	if !errors.Is(err, ErrOffline) {
		t.Errorf("Send after Closed: %v, want ErrOffline", err)
	}
}

func TestSend(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))

	conn := fix.engine.calls[first].conn

	err := fix.server.Send(context.Background(), conn, []byte(heartbeat))
	if err != nil {
		t.Fatalf("Send: %v", err)
	}

	out := fix.queue.out[len(fix.queue.out)-oneMessage]
	if string(out.msg.GetSend().GetData()) != heartbeat ||
		out.gatewayID != gatewayA ||
		out.msg.GetStationId() != station ||
		out.msg.GetConnectionId() != firstConn {
		t.Errorf(
			"published %v to %s, want Send %s to %s",
			out.msg,
			out.gatewayID,
			heartbeat,
			gatewayA,
		)
	}

	// A frame for an older connection never reaches the newer one.
	fix.handle(t, connectMsg(station, newerConn, gatewayA, ocpp16))

	err = fix.server.Send(context.Background(), conn, []byte(heartbeat))
	if !errors.Is(err, ErrOffline) {
		t.Errorf("Send to a replaced connection: %v, want ErrOffline", err)
	}
}

func TestHandle_BadMessage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		msg  *gateway.GatewayMessage
	}{
		{
			name: "no station id",
			msg:  connectMsg("", firstConn, gatewayA, ocpp16),
		},
		{
			name: "no connection id",
			msg:  connectMsg(station, "", gatewayA, ocpp16),
		},
		{
			name: "no gateway id",
			msg:  connectMsg(station, firstConn, "", ocpp16),
		},
		{
			name: "no body",
			msg: &gateway.GatewayMessage{
				StationId:    station,
				ConnectionId: firstConn,
				Body:         nil,
			},
		},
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
			name:    "open fails",
			prepare: func(fix fixture) { fix.engine.err = errBroken },
			msgs: []*gateway.GatewayMessage{
				connectMsg(station, firstConn, gatewayA, ocpp16),
			},
		},
		{
			name:    "frame fails",
			prepare: func(fixture) {},
			msgs: []*gateway.GatewayMessage{
				connectMsg(station, firstConn, gatewayA, ocpp16),
				frameMsg(station, firstConn, []byte(heartbeat)),
			},
		},
		{
			name:    "closed fails",
			prepare: func(fixture) {},
			msgs: []*gateway.GatewayMessage{
				connectMsg(station, firstConn, gatewayA, ocpp16),
				closedMsg(station, firstConn),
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
		t.Errorf("Handle: %v, want errBroken", err)
	}
}

func TestHandle_CanceledContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	for _, msg := range []*gateway.GatewayMessage{
		connectMsg(station, firstConn, gatewayA, ocpp16),
		frameMsg(station, firstConn, []byte(heartbeat)),
		closedMsg(station, firstConn),
	} {
		fix := newFixture(t)
		fix.server.AdmitUnknown = true

		err := fix.server.Handle(ctx, msg)
		if !errors.Is(err, context.Canceled) {
			t.Errorf("Handle %T: %v, want context.Canceled", msg.GetBody(), err)
		}
	}
}

func TestRun(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.queue.in = make(chan *gateway.GatewayMessage, twoMessages)

	fix.queue.in <- connectMsg("", firstConn, gatewayA, ocpp16)

	fix.queue.in <- connectMsg(station, firstConn, gatewayA, ocpp16)

	close(fix.queue.in)

	var reported []error

	err := fix.server.Run(
		context.Background(),
		func(_ *gateway.GatewayMessage, err error) {
			reported = append(reported, err)
		},
	)
	if !errors.Is(err, errBroken) {
		t.Errorf("Run: %v, want the queue error", err)
	}

	if len(reported) != oneMessage ||
		!errors.Is(reported[first], ErrBadMessage) {
		t.Errorf("reported %v, want one ErrBadMessage", reported)
	}

	if len(fix.engine.calls) != oneMessage {
		t.Errorf("engine calls %v, want one Open", fix.engine.calls)
	}
}
