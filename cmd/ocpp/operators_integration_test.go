//go:build !unit && !functional

package main

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"strings"
	"testing"

	"github.com/evcorehq/ocpp-gateway/queue"
	queuepostgres "github.com/evcorehq/ocpp-gateway/queue/postgres"
	"github.com/evcorehq/ocpp/apiserver"
	"github.com/evcorehq/ocpp/operator"
	adminpb "github.com/evcorehq/ocppapi/admin"
	"github.com/evcorehq/ocppapi/gateway"
	commandpb "github.com/evcorehq/ocppapi/ocpp16/command"
	datapb "github.com/evcorehq/ocppapi/ocpp16/data"
	deciderpb "github.com/evcorehq/ocppapi/ocpp16/decider"
	eventspb "github.com/evcorehq/ocppapi/ocpp16/events"
	typespb "github.com/evcorehq/ocppapi/ocpp16/types"
	"github.com/evcorehq/testkit/testdb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	secondName = "Energía Sur"
	secondSlug = "energia-sur"
	secondNode = "gateway-operators"

	firstVendor  = "VendorA"
	secondVendor = "VendorB"

	authorizeTag = `[2,"auth-1","Authorize",{"idTag":"TAG1"}]`
	resetDone    = `{"status":"Accepted"}`
)

// answeringCSMS is a CSMS that gives every idTag the same status.
type answeringCSMS struct {
	deciderpb.UnimplementedDeciderServiceServer

	status typespb.AuthorizationStatus
}

func (c answeringCSMS) Authorize(
	context.Context, *deciderpb.AuthorizeRequest,
) (*deciderpb.AuthorizeResponse, error) {
	info := new(typespb.IdTagInfo)
	info.Status = c.status

	return &deciderpb.AuthorizeResponse{IdTagInfo: info}, nil
}

// serveCSMS serves a CSMS that gives every idTag the status, and returns its
// address.
func serveCSMS(t *testing.T, given typespb.AuthorizationStatus) string {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", anyPort)
	if err != nil {
		t.Fatal(err)
	}

	server := grpc.NewServer()
	//nolint:exhaustruct_v5 // the embedded type answers Unimplemented.
	deciderpb.RegisterDeciderServiceServer(
		server, answeringCSMS{status: given},
	)

	go func() { _ = server.Serve(listener) }()

	t.Cleanup(server.Stop)

	return listener.Addr().String()
}

// bearerToken sends an API token with each call.
type bearerToken string

var _ credentials.PerRPCCredentials = bearerToken("")

func (b bearerToken) GetRequestMetadata(
	context.Context, ...string,
) (map[string]string, error) {
	return map[string]string{"authorization": "Bearer " + string(b)}, nil
}

func (bearerToken) RequireTransportSecurity() bool { return false }

// tenant is an operator with one station: its CSMS, and the gateway of its
// station.
type tenant struct {
	node *queuepostgres.Gateway
	conn *grpc.ClientConn
	slug string
	// id is empty for the default operator.
	id string
}

// pair holds two operators of one engine.
type pair struct {
	first, second tenant
}

// newTenant returns the operator that token gives, on the APIs at address.
func newTenant(
	t *testing.T, node *queuepostgres.Gateway, address, token, slug string,
) tenant {
	t.Helper()

	conn, err := grpc.NewClient(
		address,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithPerRPCCredentials(bearerToken(token)),
	)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	return tenant{node: node, conn: conn, slug: slug, id: ""}
}

// publish sends a message of the station to the core.
func (o tenant) publish(t *testing.T, message *gateway.GatewayMessage) {
	t.Helper()

	message.OperatorSlug = o.slug
	message.StationId = restartStation
	// Both stations have this connection id, which never happens: so nothing
	// but the operator tells them apart.
	message.ConnectionId = restartConnection
	message.GatewayId = secondNode

	body, err := proto.Marshal(message)
	if err != nil {
		t.Fatal(err)
	}

	err = o.node.Publish(t.Context(), queue.Message{
		StationID: queue.StationID(o.slug, restartStation),
		Node:      "", Body: body,
	})
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
}

// receive returns the next message of the core, which must be for the station
// of this operator.
func (o tenant) receive(t *testing.T) *gateway.CoreMessage {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), startTimeout)
	defer cancel()

	delivery, err := o.node.Receive(ctx)
	if err != nil {
		t.Fatalf("no message of the core: %v", err)
	}

	message := new(gateway.CoreMessage)

	err = proto.Unmarshal(delivery.Message().Body, message)
	if err != nil {
		t.Fatal(err)
	}

	err = delivery.Ack(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if message.GetOperatorSlug() != o.slug {
		t.Fatalf("message for %q, want %q: %v",
			message.GetOperatorSlug(), o.slug, message)
	}

	return message
}

// frame sends an OCPP-J frame of the station.
func (o tenant) frame(t *testing.T, text string) {
	t.Helper()

	//nolint:exhaustruct_v5 // publish sets the other fields
	o.publish(t, &gateway.GatewayMessage{
		Subprotocol: restartVersion,
		Body: &gateway.GatewayMessage_Frame{Frame: &gateway.Frame{
			Data: []byte(text), ReceivedAt: timestamppb.Now(),
		}},
	})
}

// answer sends a CALL of the station and returns the answer of the core.
func (o tenant) answer(t *testing.T, call string) string {
	t.Helper()

	o.frame(t, call)

	return string(o.receive(t).GetSend().GetData())
}

// connect creates the station CP001, connects it and boots it as a product of
// vendor.
func (o tenant) connect(t *testing.T, vendor string) {
	t.Helper()

	request := new(adminpb.CreateStationRequest)
	request.StationId = restartStation

	_, err := o.admin().CreateStation(t.Context(), request)
	if err != nil {
		t.Fatalf("CreateStation: %v", err)
	}

	offer := new(gateway.Connect)
	offer.Subprotocols = []string{restartVersion}

	//nolint:exhaustruct_v5 // publish sets the other fields
	o.publish(t, &gateway.GatewayMessage{
		Body: &gateway.GatewayMessage_Connect{Connect: offer},
	})

	result := o.receive(t).GetConnectResult()
	if result.GetAccepted() == nil {
		t.Fatalf("ConnectResult of %s: %v, want accepted", o.slug, result)
	}

	o.answer(t, `[2,"boot-1","BootNotification",{"chargePointVendor":"`+
		vendor+`","chargePointModel":"M"}]`)
}

// admin returns the client for the stations.
//
//nolint:ireturn // the generated client is an interface.
func (o tenant) admin() adminpb.AdministrationServiceClient {
	return adminpb.NewAdministrationServiceClient(o.conn)
}

// wantVendor checks the state of the station in the Data API, and its events.
func (o tenant) wantVendor(t *testing.T, vendor string) {
	t.Helper()

	found, err := datapb.NewDataServiceClient(o.conn).GetChargePoint(
		t.Context(), &datapb.GetChargePointRequest{StationId: restartStation},
	)
	boot := found.GetChargePoint().GetBootNotification()

	if got := boot.GetChargePointVendor(); err != nil || got != vendor {
		t.Errorf("%s: vendor %q, %v; want %q", o.slug, got, err, vendor)
	}

	ctx, cancel := context.WithTimeout(t.Context(), startTimeout)
	defer cancel()

	stream, err := eventspb.NewEventsServiceClient(o.conn).Subscribe(
		ctx, new(eventspb.SubscribeRequest),
	)
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}

	// The two events of the station are the first two that the operator gets.
	if event := receive(t, stream); event.GetConnected() == nil {
		t.Errorf("%s: first event %v, want Connected", o.slug, event)
	}

	event := receive(t, stream).GetBootNotification()
	if got := event.GetChargePointVendor(); got != vendor {
		t.Errorf("%s: event %v, want a boot of %s", o.slug, event, vendor)
	}
}

// reset sends a Reset to the station, which accepts it.
func (o tenant) reset(t *testing.T) {
	t.Helper()

	request := new(commandpb.ResetRequest)
	request.StationId = restartStation
	request.Type = commandpb.ResetType_RESET_TYPE_SOFT

	done := make(chan error, oneResult)

	go func() {
		_, err := commandpb.NewCommandServiceClient(o.conn).Reset(
			t.Context(), request,
		)
		done <- err
	}()

	// [2,"<UniqueId>","Reset",{...}]
	call := string(o.receive(t).GetSend().GetData())
	_, rest, _ := strings.Cut(call, `[2,"`)
	uniqueID, _, _ := strings.Cut(rest, `"`)
	o.frame(t, `[3,"`+uniqueID+`",`+resetDone+`]`)

	err := <-done
	if err != nil {
		t.Errorf("Reset for %s: %v (CALL %s)", o.slug, err, call)
	}
}

// twoOperators runs the core with the default operator and a second one. Each
// has a CSMS of its own: the first accepts every idTag, the second blocks it.
//
// It returns the two operators.
func twoOperators(
	t *testing.T, database *sql.DB,
) pair {
	t.Helper()

	address, stop := startRun(t, database, map[string]string{
		"OCPP_DECIDER_ADDRESS": serveCSMS(
			t, typespb.AuthorizationStatus_AUTHORIZATION_STATUS_ACCEPTED,
		),
	})
	t.Cleanup(func() { stop() })

	node, err := queuepostgres.NewGateway(database, secondNode)
	if err != nil {
		t.Fatal(err)
	}

	first := newTenant(t, node, address, apiToken, queue.DefaultOperator)

	created, err := first.operators().CreateOperator(
		t.Context(), &adminpb.CreateOperatorRequest{
			Name: secondName, Slug: "",
			DeciderAddress: serveCSMS(
				t, typespb.AuthorizationStatus_AUTHORIZATION_STATUS_BLOCKED,
			),
		},
	)
	if err != nil {
		t.Fatalf("CreateOperator: %v", err)
	}

	second := newTenant(
		t, node, address, created.GetApiToken(),
		created.GetOperator().GetSlug(),
	)

	second.id = created.GetOperator().GetOperatorId()

	return pair{first: first, second: second}
}

// operators returns the client for the operators.
//
//nolint:ireturn // the generated client is an interface.
func (o tenant) operators() adminpb.OperatorServiceClient {
	return adminpb.NewOperatorServiceClient(o.conn)
}

// Two operators both have a station CP001, and share one engine. Each one
// gets only its own state, events, commands and decisions (docs/adr/0040).
func TestRun_TwoOperatorsWithOneIdentity(t *testing.T) {
	t.Parallel()

	both := twoOperators(t, testdb.Pool(t))
	first, second := both.first, both.second

	if second.slug != secondSlug {
		t.Errorf("slug = %q, want %q", second.slug, secondSlug)
	}

	first.connect(t, firstVendor)
	second.connect(t, secondVendor)

	first.wantVendor(t, firstVendor)
	second.wantVendor(t, secondVendor)

	for _, step := range []struct {
		want  string
		owner tenant
	}{
		{want: `"Accepted"`, owner: first},
		{want: `"Blocked"`, owner: second},
	} {
		got := step.owner.answer(t, authorizeTag)
		if !strings.Contains(got, step.want) {
			t.Errorf("Authorize at %s: %s, want %s",
				step.owner.slug, got, step.want)
		}

		step.owner.reset(t)
	}

	// The end of one station is not the end of the other one.
	_, err := first.admin().DeleteStation(
		t.Context(), &adminpb.DeleteStationRequest{StationId: restartStation},
	)
	if err != nil {
		t.Fatalf("DeleteStation: %v", err)
	}

	if first.receive(t).GetClose() == nil {
		t.Error("the deleted station stays connected")
	}

	second.wantVendor(t, secondVendor)
	second.reset(t)
}

// Changes of an operator count at once: its Decider, its token and its end.
// Only the default operator can make them.
func TestRun_ChangesOperator(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	both := twoOperators(t, testdb.Pool(t))
	first, second := both.first, both.second
	second.connect(t, secondVendor)

	_, err := second.operators().ListOperators(
		ctx, new(adminpb.ListOperatorsRequest),
	)
	if status.Code(err) != codes.PermissionDenied {
		t.Errorf("ListOperators of the second operator: %v", err)
	}

	_, err = first.operators().SetOperatorDecider(
		ctx, &adminpb.SetOperatorDeciderRequest{
			OperatorId: second.id,
			DeciderAddress: serveCSMS(
				t, typespb.AuthorizationStatus_AUTHORIZATION_STATUS_EXPIRED,
			),
		},
	)
	if err != nil {
		t.Fatalf("SetOperatorDecider: %v", err)
	}

	if got := second.answer(t, authorizeTag); !strings.Contains(
		got, `"Expired"`,
	) {
		t.Errorf("Authorize = %s, want the answer of the new Decider", got)
	}

	_, err = first.operators().DeleteOperator(
		ctx, &adminpb.DeleteOperatorRequest{OperatorId: second.id},
	)
	if status.Code(err) != codes.FailedPrecondition {
		t.Errorf("DeleteOperator with a station: %v", err)
	}

	_, err = first.operators().ReplaceOperatorToken(
		ctx, &adminpb.ReplaceOperatorTokenRequest{OperatorId: second.id},
	)
	if err != nil {
		t.Fatalf("ReplaceOperatorToken: %v", err)
	}

	_, err = second.admin().ListStations(
		ctx, new(adminpb.ListStationsRequest),
	)
	if status.Code(err) != codes.Unauthenticated {
		t.Errorf("ListStations with the old token: %v", err)
	}
}

// A program that starts again with another token and Decider gives them to the
// default operator, and keeps the other operators.
func TestSetDefault(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	database := testdb.Pool(t)

	prepare(t, database)

	const oldToken = "first"

	for _, token := range []string{oldToken, "second"} {
		composed := newDatabaseCore(database, noCSMS, quiet(), noRecord())

		err := composed.setDefault(ctx, token, token+":1")
		if err != nil {
			t.Fatalf("setDefault: %v", err)
		}

		found, err := composed.operators.config.Operators.ByToken(
			ctx, operator.HashToken(token),
		)
		if err != nil || !found.IsDefault() ||
			found.DeciderAddress != token+":1" {
			t.Errorf("ByToken(%s) = %+v, %v", token, found, err)
		}
	}

	_, err := newDatabaseCore(database, noCSMS, quiet(), noRecord()).
		operators.Services(ctx, oldToken)
	if !errors.Is(err, apiserver.ErrUnknownToken) {
		t.Errorf("the token of the program before: %v", err)
	}
}
