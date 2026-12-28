//go:build !unit && !functional

package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/evcorehq/ocpp/migrations"
	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/ocpp/postgres"
	"github.com/evcorehq/ocpp16/chargepoint"
	"github.com/evcorehq/ocpp16/decider"
	"github.com/evcorehq/ocpp16j"
	"github.com/evcorehq/ocpp16messages/starttransaction"
	types "github.com/evcorehq/ocpp16types"
	"github.com/evcorehq/ocppapi/gateway"
	eventspb "github.com/evcorehq/ocppapi/ocpp16/events"
	"github.com/evcorehq/ocppcore/registry"
	"github.com/evcorehq/ocppqueue/memory"
	"github.com/evcorehq/testkit/testdb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	restartStation    = "CP001"
	restartConnection = "0190a5c8-0000-7000-8000-000000000001"
	restartVersion    = "ocpp1.6"
	connectorOne      = 1
	// goingAway is the close code 1001 (RFC 6455 section 7.4.1).
	goingAway = 1001
	// anyPort is any free port of this host.
	anyPort = "127.0.0.1:0"
)

// callWait bounds the wait for an answer that never comes.
const callWait = 500 * time.Millisecond

// A core that starts on the database of another one knows the station's
// connection and session. It sends a command at once, before the station
// sends a frame.
func TestCore_RestartKeepsConnection(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	database := testdb.Pool(t)
	broker := memory.NewBroker()
	logger := slog.New(slog.DiscardHandler)

	prepare(t, database)

	before := newDatabaseCore(
		database, broker.Open(), noCSMS, logger, noRecord(),
	)

	connect(t, before)

	after := newDatabaseCore(
		database, broker.Open(), noCSMS, logger, noRecord(),
	)

	route, err := defaultCore(t, after).link.Route(ctx, restartStation)
	if err != nil || route.ConnectionID != restartConnection {
		t.Fatalf("Route = %+v, %v; want connection %s",
			route, err, restartConnection)
	}

	served := make(chan error, oneResult)
	serving, stop := context.WithCancel(ctx)

	go func() { served <- after.serve(serving) }()

	defer func() {
		stop()

		err := <-served
		if err != nil {
			t.Errorf("serve: %v", err)
		}
	}()

	// Nobody answers here, so the wait ends with the context. An unknown
	// session would fail at once as offline.
	waitCtx, cancel := context.WithTimeout(ctx, callWait)
	defer cancel()

	_, err = caller16{defaultCore(t, after).commands}.Call(
		waitCtx, restartStation, resetCall(t),
	)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Call: %v, want a CALL that waits for its answer", err)
	}
}

// noCSMS is the dialFunc of a core without a CSMS.
func noCSMS(string) (deciders, func() error, error) {
	return dialDecider("")
}

// defaultCore returns the core of the default operator.
func defaultCore(t *testing.T, composed *core) *operatorCore {
	t.Helper()

	_, err := composed.operators.Server(t.Context(), gateway.DefaultOperator)
	if err != nil {
		t.Fatalf("default operator: %v", err)
	}

	return composed.operators.cores[operator.DefaultID]
}

// prepare makes the tables of the core, and the station.
func prepare(t *testing.T, database *sql.DB) {
	t.Helper()

	err := migrations.Up(t.Context(), database)
	if err != nil {
		t.Fatalf("migrations: %v", err)
	}

	err = postgres.NewStations(database, operator.DefaultID).Create(
		t.Context(), registry.New(restartStation),
	)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
}

func resetCall(t *testing.T) ocpp16j.Call {
	t.Helper()

	uniqueId, err := ocpp16j.NewUniqueId("reset-1")
	if err != nil {
		t.Fatalf("NewUniqueId: %v", err)
	}

	call, err := ocpp16j.NewCall(
		uniqueId, ocpp16j.ActionReset, json.RawMessage(`{"type":"Hard"}`),
	)
	if err != nil {
		t.Fatalf("NewCall: %v", err)
	}

	return call
}

// handle passes a message of the station's open connection to composed.
func handle(t *testing.T, composed *core, message *gateway.GatewayMessage) {
	t.Helper()

	message.StationId = restartStation
	message.ConnectionId = restartConnection
	message.GatewayId = "gateway-1"
	message.BootId = nodeBoot

	err := composed.link.Handle(t.Context(), message)
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
}

func connect(t *testing.T, composed *core) {
	t.Helper()

	//nolint:exhaustruct_v5 // handle sets the other fields
	handle(t, composed, &gateway.GatewayMessage{
		Traceparent: "",
		Body: &gateway.GatewayMessage_Connect{
			Connect: &gateway.Connect{
				Subprotocols: []string{restartVersion},
			},
		},
	})
}

func frame(t *testing.T, composed *core, text string) {
	t.Helper()

	//nolint:exhaustruct_v5 // handle sets the other fields
	handle(t, composed, &gateway.GatewayMessage{
		Traceparent: "",
		Subprotocol: restartVersion,
		Body: &gateway.GatewayMessage_Frame{
			Frame: &gateway.Frame{
				Data:       []byte(text),
				ReceivedAt: timestamppb.Now(),
			},
		},
	})
}

// acceptStart is a CSMS that accepts every StartTransaction.req.
type acceptStart struct {
	decider.Decider
}

func (acceptStart) StartTransaction(
	context.Context, chargepoint.Identity, starttransaction.Req,
) (types.IdTagInfo, error) {
	return types.NewIdTagInfo(types.IdTagInfoFields{
		ExpiryDate:  nil,
		ParentIdTag: nil,
		Status:      types.AuthorizationStatusAccepted,
	})
}

// A transaction that one core started stops on the next core.
func TestCore_RestartKeepsTransaction(t *testing.T) {
	t.Parallel()

	const (
		firstId = 1
		start   = `[2,"start-1","StartTransaction",{"connectorId":1,` +
			`"idTag":"TAG1","meterStart":0,` +
			`"timestamp":"2026-12-21T10:00:00Z"}]`
		stop = `[2,"stop-1","StopTransaction",{"transactionId":1,` +
			`"meterStop":10,"timestamp":"2026-12-21T10:05:00Z"}]`
	)

	ctx := t.Context()
	database := testdb.Pool(t)
	broker := memory.NewBroker()
	logger := slog.New(slog.DiscardHandler)
	csms := func(string) (deciders, func() error, error) {
		_, hangUp, err := noCSMS("")

		return deciders{
			ocpp16: acceptStart{Decider: nil}, ocpp201: nil,
			ocpp21: nil,
		}, hangUp, err
	}

	prepare(t, database)

	before := newDatabaseCore(
		database, broker.Open(), csms, logger, noRecord(),
	)
	connect(t, before)
	frame(t, before, start)

	after := newDatabaseCore(
		database, broker.Open(), csms, logger, noRecord(),
	)
	frame(t, after, stop)

	transactionId, err := types.NewInteger(firstId)
	if err != nil {
		t.Fatalf("NewInteger: %v", err)
	}

	saved, err := postgres.NewStore16(database, operator.DefaultID).Transaction(
		ctx, restartStation, transactionId,
	)
	if err != nil {
		t.Fatalf("Transaction: %v", err)
	}

	if _, stopped := saved.StopRequest(); !stopped {
		t.Errorf("Transaction = %+v, want it stopped", saved)
	}
}

// closeStation closes the open connection of the station.
func closeStation(t *testing.T, composed *core) {
	t.Helper()

	//nolint:exhaustruct_v5 // handle sets the other fields
	handle(t, composed, &gateway.GatewayMessage{
		Traceparent: "",
		Subprotocol: restartVersion,
		Body: &gateway.GatewayMessage_Closed{
			Closed: &gateway.Closed{Code: goingAway, Reason: "bye"},
		},
	})
}

// subscribe serves the API of composed and follows its events after the one
// with the given id. The function it returns stops the core.
func subscribe(
	t *testing.T,
	composed *core,
	afterEventId string,
) (grpc.ServerStreamingClient[eventspb.SubscribeResponse], func()) {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", anyPort)
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}

	server := grpc.NewServer()
	defaultCore(t, composed).register(server, composed.stopped)

	go func() { _ = server.Serve(listener) }()

	t.Cleanup(server.Stop)

	conn, err := grpc.NewClient(
		listener.Addr().String(),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	stream, err := eventspb.NewEventsServiceClient(conn).Subscribe(
		t.Context(), &eventspb.SubscribeRequest{AfterEventId: afterEventId},
	)
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	served := make(chan error, oneResult)

	go func() { served <- composed.serve(ctx) }()

	return stream, func() {
		cancel()

		err := <-served
		if err != nil {
			t.Errorf("serve: %v", err)
		}
	}
}

// receive returns the next event of stream.
func receive(
	t *testing.T,
	stream grpc.ServerStreamingClient[eventspb.SubscribeResponse],
) *eventspb.Event {
	t.Helper()

	response, err := stream.Recv()
	if err != nil {
		t.Fatalf("Recv: %v", err)
	}

	return response.GetEvent()
}

// A CSMS that follows the events of one core goes on with the next core
// after the last event it handled, and misses none.
func TestCore_RestartKeepsEvents(t *testing.T) {
	t.Parallel()

	const available = `[2,"status-1","StatusNotification",{"connectorId":1,` +
		`"errorCode":"NoError","status":"Available"}]`

	database := testdb.Pool(t)
	broker := memory.NewBroker()
	logger := slog.New(slog.DiscardHandler)

	prepare(t, database)

	before := newDatabaseCore(
		database, broker.Open(), noCSMS, logger, noRecord(),
	)
	stream, stop := subscribe(t, before, "")

	connect(t, before)
	connect(t, before)

	first := receive(t, stream)
	if first.GetConnected().GetSubprotocol() != restartVersion ||
		first.GetStationId() != restartStation {
		t.Errorf("first event = %v, want Connected", first)
	}

	frame(t, before, available)
	stop()

	// The stop ends the stream, so the CSMS subscribes again.
	_, err := stream.Recv()
	for err == nil {
		_, err = stream.Recv()
	}

	if status.Code(err) != codes.Unavailable {
		t.Errorf("Recv after the stop: %v, want Unavailable", err)
	}

	after := newDatabaseCore(
		database, broker.Open(), noCSMS, logger, noRecord(),
	)
	closeStation(t, after)
	closeStation(t, after)

	stream, _ = subscribe(t, after, first.GetEventId())

	second := receive(t, stream)
	if second.GetStatusNotification().GetConnectorId() != connectorOne {
		t.Errorf("second event = %v, want StatusNotification", second)
	}

	third := receive(t, stream)
	if third.GetDisconnected().GetCode() != goingAway {
		t.Errorf("third event = %v, want Disconnected", third)
	}
}
