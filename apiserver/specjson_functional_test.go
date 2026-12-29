//go:build !unit && !integration

package apiserver_test

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/evcorehq/ocpp/apiserver"
	"github.com/evcorehq/ocppapi/command"
	"github.com/evcorehq/ocppapi/data"
	"github.com/evcorehq/ocppapi/events"
	events16 "github.com/evcorehq/ocppapi/ocpp16/events"
	data201 "github.com/evcorehq/ocppapi/ocpp201/data"
	"github.com/evcorehq/ocppapi/ocpp21/types"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	resetPath = stationPath + stationID + "/commands/Reset"
	// resetAnswer is the Reset.conf of the station, in the form of the spec.
	resetAnswer = `{"status":"Accepted"}`
	resetTool   = "Reset"
)

// resetter is a Command service that accepts an OnIdle reset of the station.
type resetter struct {
	command.UnimplementedCommandServiceServer
}

func (resetter) Reset(
	_ context.Context, request *command.ResetRequest,
) (*command.ResetResponse, error) {
	if request.GetStationId() != stationID ||
		request.GetType() !=
			command.ResetEnumType_RESET_ENUM_TYPE_ON_IDLE {
		//nolint:wrapcheck // a service returns a status as it is.
		return nil, status.Error(codes.NotFound, "no such reset")
	}

	answer := new(command.ResetResponse)
	answer.Status = types.ResetStatusEnumType_RESET_STATUS_ENUM_TYPE_ACCEPTED

	return answer, nil
}

// states is a Data service whose station has no transaction.
type states struct {
	data.UnimplementedDataServiceServer
}

func (states) GetState(
	context.Context, *data.GetStateRequest,
) (*data.GetStateResponse, error) {
	return &data.GetStateResponse{State: &data.GetStateResponse_Ocpp201{
		Ocpp201: new(data201.ChargingStation),
	}}, nil
}

// startSpec serves the services whose messages have values of the spec, and
// returns the address.
func startSpec(tb testing.TB) string {
	tb.Helper()

	all := new(apiserver.Services)
	command.RegisterCommandServiceServer(all, new(resetter))
	data.RegisterDataServiceServer(all, new(states))
	events.RegisterEventsServiceServer(all, new(firmwareStream))

	source, err := new(net.ListenConfig).Listen(tb.Context(), network, loopback)
	check(tb, err)

	return serveOn(tb, source, all, apiserver.OneToken(token, all))
}

// post sends body to Reset.
func post(t *testing.T, address, body string) (int, string) {
	t.Helper()

	return request(t, http.MethodPost, scheme+address+resetPath, body, nil)
}

// REST takes and gives the values of the spec: "OnIdle", not the name that
// the proto has for it (OCPP 2.1 Part 2, Messages, section 1.70).
func TestREST_valuesOfTheSpec(t *testing.T) {
	t.Parallel()

	address := startSpec(t)

	code, body := post(t, address, `{"type":"OnIdle"}`)
	if code != http.StatusOK || body != resetAnswer {
		t.Errorf("Reset: %d %s, want %s", code, body, resetAnswer)
	}

	for given, want := range map[string]string{
		`{"type":"RESET_ENUM_TYPE_ON_IDLE"}`: `type: not a value`,
		`{"type":"OnIdle","kind":1}`:         `kind: the message has no such`,
		`{`:                                  `unexpected EOF`,
		`{"type":"OnIdle"} {}`:               `text after the message`,
		`{"type":"OnIdle"}]`:                 `text after the message`,
	} {
		code, body = post(t, address, given)
		if code != http.StatusBadRequest || !strings.Contains(body, want) {
			t.Errorf("Reset with %s: %d %s, want %s", given, code, body, want)
		}
	}
}

// The state says in which OCPP version the station reported it.
func TestREST_state(t *testing.T) {
	t.Parallel()

	code, body := request(t, http.MethodGet,
		scheme+startSpec(t)+stationPath+stationID+"/state", "", nil)
	if code != http.StatusOK || !strings.HasPrefix(body, `{"ocpp201":{`) {
		t.Errorf("state: %d %s", code, body)
	}
}

// firmwareStream is an Events service that sends one
// FirmwareStatusNotification.req of OCPP 1.6 and then fails.
type firmwareStream struct {
	events.UnimplementedEventsServiceServer
}

func (firmwareStream) Subscribe(
	_ *events.SubscribeRequest,
	target grpc.ServerStreamingServer[events.SubscribeResponse],
) error {
	event := new(events.Event)
	event.EventId = newEvent
	event.Body = &events.Event_Ocpp16{Ocpp16: &events16.Event{
		Body: &events16.Event_FirmwareStatusNotification{
			FirmwareStatusNotification: &events16.FirmwareStatusNotification{
				Status: events16.FirmwareStatus_FIRMWARE_STATUS_DOWNLOADED,
			},
		},
	}}

	err := target.Send(&events.SubscribeResponse{Event: event})
	if err != nil {
		return err //nolint:wrapcheck // a service returns a status.
	}

	//nolint:wrapcheck // a service returns a status as it is.
	return status.Error(codes.Unavailable, "the core stops")
}

// The stream of events has the values of the spec too, and its last line can
// be an error.
func TestREST_events(t *testing.T) {
	t.Parallel()

	code, body := request(
		t, http.MethodGet, scheme+startSpec(t)+"/v1/events", "", nil,
	)

	line, last, _ := strings.Cut(body, "\n")
	if code != http.StatusOK ||
		!strings.HasPrefix(line, `{"result":{"event":{`) ||
		!strings.Contains(line, `"ocpp16":{"firmwareStatusNotification":`+
			`{"status":"Downloaded"}}`) {
		t.Errorf("event: %d %s", code, line)
	}

	if !strings.HasPrefix(last, `{"error":{`) ||
		!strings.Contains(last, "the core stops") {
		t.Errorf("last line = %s, want the error", last)
	}
}

// An MCP tool takes and gives the values of the spec.
func TestMCP_valuesOfTheSpec(t *testing.T) {
	t.Parallel()

	calls := connectAs(t, startSpec(t), token)

	for arguments, want := range map[string]string{
		`{"stationId":"CP001","type":"OnIdle"}`: resetAnswer,
		`{"stationId":"CP001","type":"onIdle"}`: "InvalidArgument: type: ",
	} {
		params := new(mcp.CallToolParams)
		params.Name = resetTool
		params.Arguments = json.RawMessage(arguments)

		result, err := calls.CallTool(t.Context(), params)
		check(t, err)

		if got := words(t, result); !strings.HasPrefix(got, want) {
			t.Errorf("Reset(%s) = %s, want %s", arguments, got, want)
		}
	}
}
