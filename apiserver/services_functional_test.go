//go:build !unit && !integration

package apiserver_test

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/evcorehq/ocpp/apiserver"
	"github.com/evcorehq/ocppapi/admin"
	"github.com/evcorehq/ocppapi/ocpp16/events"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

const (
	// otherToken gives the services of another operator, and brokenToken
	// makes the lookup fail.
	otherToken  = "fedcba9876543210fedcba9876543210"
	brokenToken = "broken"
	ownName     = "own"
	otherName   = "other"
)

var errLookup = errors.New("no database")

// owned is an Administration service whose stations all have one name, and an
// Events service whose event has it as its id.
type owned struct {
	admin.UnimplementedAdministrationServiceServer
	events.UnimplementedEventsServiceServer

	name string
}

func (o owned) GetStation(
	context.Context, *admin.GetStationRequest,
) (*admin.GetStationResponse, error) {
	found := new(admin.Station)
	found.StationId = o.name

	return &admin.GetStationResponse{Station: found}, nil
}

func (o owned) Subscribe(
	_ *events.SubscribeRequest,
	target grpc.ServerStreamingServer[events.SubscribeResponse],
) error {
	event := new(events.Event)
	event.EventId = o.name

	//nolint:wrapcheck // a service returns a status as it is.
	return target.Send(&events.SubscribeResponse{Event: event})
}

// twoTokens gives the services of two operators. Only the first one has the
// OperatorService.
type twoTokens map[string]*apiserver.Services

func (access twoTokens) Services(
	_ context.Context, token string,
) (*apiserver.Services, error) {
	if token == brokenToken {
		return nil, errLookup
	}

	found, ok := access[token]
	if !ok {
		return nil, apiserver.ErrUnknownToken
	}

	return found, nil
}

// servicesOf returns the services of the operator with the name.
func servicesOf(name string) *apiserver.Services {
	given := new(apiserver.Services)
	//nolint:exhaustruct_v5 // the embedded types answer Unimplemented.
	service := owned{name: name}
	admin.RegisterAdministrationServiceServer(given, service)
	events.RegisterEventsServiceServer(given, service)

	return given
}

// startTwo serves the APIs of two operators and returns the address.
func startTwo(t *testing.T) string {
	t.Helper()

	own := servicesOf(ownName)
	admin.RegisterOperatorServiceServer(
		own, new(admin.UnimplementedOperatorServiceServer),
	)

	source, err := new(net.ListenConfig).Listen(t.Context(), network, loopback)
	check(t, err)

	return serveOn(t, source, own, twoTokens{
		token: own, otherToken: servicesOf(otherName),
	})
}

// The token selects the operator in gRPC, REST and MCP. Each operator gets
// its own stations and events (docs/adr/0040).
func TestServer_TokenSelectsServices(t *testing.T) {
	t.Parallel()

	address := startTwo(t)

	for given, want := range map[string]string{
		token: ownName, otherToken: otherName,
	} {
		wantOwner(t, address, given, want)
	}
}

// wantOwner checks that the client with the token given gets what the operator
// want has.
func wantOwner(t *testing.T, address, given, want string) {
	t.Helper()

	conn := dial(t, address, given, insecure.NewCredentials())

	answer, err := admin.NewAdministrationServiceClient(conn).GetStation(
		t.Context(), new(admin.GetStationRequest),
	)
	if got := answer.GetStation().GetStationId(); got != want {
		t.Errorf("gRPC: station = %q, %v; want %q", got, err, want)
	}

	open, err := events.NewEventsServiceClient(conn).Subscribe(
		withToken(t.Context(), given), new(events.SubscribeRequest),
	)
	check(t, err)

	event, err := open.Recv()
	if got := event.GetEvent().GetEventId(); got != want {
		t.Errorf("event = %q, %v; want %q", got, err, want)
	}

	code, body := sendAs(t, given, scheme+address+stationPath+stationID)
	if code != http.StatusOK ||
		!strings.Contains(body, `"stationId":"`+want+`"`) {
		t.Errorf("REST: %d %s, want %q", code, body, want)
	}

	text := words(t, callTool(t, connectAs(t, address, given), "{}"))
	if !strings.Contains(text, want) {
		t.Errorf("MCP: %s, want %q", text, want)
	}
}

// sendAs sends a GET request with a token.
func sendAs(t *testing.T, given, url string) (int, string) {
	t.Helper()

	return send(t, new(http.Client), http.MethodGet, url, "",
		http.Header{authorization: {bearer + given}})
}

// A service that the token does not give is refused, also when the token of
// another client gives it.
func TestServer_DeniesService(t *testing.T) {
	t.Parallel()

	address := startTwo(t)

	for given, want := range map[string]codes.Code{
		token: codes.Unimplemented, otherToken: codes.PermissionDenied,
		wrongToken: codes.Unauthenticated,
	} {
		conn := dial(t, address, given, insecure.NewCredentials())

		_, err := admin.NewOperatorServiceClient(conn).ListOperators(
			t.Context(), new(admin.ListOperatorsRequest),
		)
		if status.Code(err) != want {
			t.Errorf("ListOperators with %q: %v, want %v", given, err, want)
		}
	}

	code, _ := sendAs(t, otherToken, scheme+address+"/v1/operators")
	if code != http.StatusForbidden {
		t.Errorf("REST: status %d, want 403", code)
	}
}

// When the server cannot look a token up, the client may try again: the token
// is not wrong.
func TestServer_TokenLookupFails(t *testing.T) {
	t.Parallel()

	address := startTwo(t)
	conn := dial(t, address, brokenToken, insecure.NewCredentials())

	_, err := admin.NewAdministrationServiceClient(conn).GetStation(
		t.Context(), new(admin.GetStationRequest),
	)
	if status.Code(err) != codes.Unavailable ||
		strings.Contains(err.Error(), errLookup.Error()) {
		t.Errorf("GetStation: %v, want Unavailable without the cause", err)
	}

	code, body := sendAs(t, brokenToken, scheme+address+stationPath+stationID)
	if code != http.StatusServiceUnavailable ||
		strings.Contains(body, errLookup.Error()) {
		t.Errorf("REST: %d %s, want 503 without the cause", code, body)
	}
}
