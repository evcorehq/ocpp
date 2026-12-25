//go:build !unit && !integration

package apiserver_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/evcorehq/ocpp/internal/apiserver"
	"github.com/evcorehq/ocppapi/admin"
	"github.com/evcorehq/ocppapi/ocpp16/events"
	"github.com/evcorehq/ocppapi/openapi"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

const (
	stationID = "CP001"
	scheme    = "http://"
	network   = "tcp"
	loopback  = "127.0.0.1:0"
	jsonType  = "application/json"
	waitTime  = 5 * time.Second
	shortTime = 50 * time.Millisecond
	oneResult = 1
	// newEvent is the event that the stream sends.
	newEvent = "event-1"
)

// station is an Administration service that knows one station.
type station struct {
	admin.UnimplementedAdministrationServiceServer
}

func (station) GetStation(
	_ context.Context,
	request *admin.GetStationRequest,
) (*admin.GetStationResponse, error) {
	if request.GetStationId() != stationID {
		//nolint:wrapcheck // a service returns a status as it is.
		return nil, status.Error(codes.NotFound, "no such station")
	}

	found := new(admin.Station)
	found.StationId = stationID

	return &admin.GetStationResponse{Station: found}, nil
}

// stream is an Events service that sends one event and stays open until the
// client leaves.
type stream struct {
	events.UnimplementedEventsServiceServer
}

func (stream) Subscribe(
	_ *events.SubscribeRequest,
	target grpc.ServerStreamingServer[events.SubscribeResponse],
) error {
	event := new(events.Event)
	event.EventId = newEvent

	err := target.Send(&events.SubscribeResponse{Event: event})
	<-target.Context().Done()

	return err //nolint:wrapcheck // a service returns a status as it is.
}

// start serves the two services and returns the address.
func start(t *testing.T) string {
	t.Helper()

	server := grpc.NewServer()
	admin.RegisterAdministrationServiceServer(server, new(station))
	events.RegisterEventsServiceServer(server, new(stream))

	served, err := apiserver.New(
		t.Context(), server, slog.New(slog.DiscardHandler),
	)
	check(t, err)

	source, err := new(net.ListenConfig).Listen(t.Context(), network, loopback)
	check(t, err)

	result := make(chan error, oneResult)

	go func() { result <- served.Serve(t.Context(), source) }()

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), waitTime)
		defer cancel()

		_ = source.Close()

		served.Shutdown(ctx)
		check(t, ctx.Err())
		check(t, <-result)
	})

	return source.Addr().String()
}

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// request sends an HTTP request and returns the status and the body.
func request(
	t *testing.T, method, url, body string, header http.Header,
) (int, string) {
	t.Helper()

	sent, err := http.NewRequestWithContext(
		t.Context(), method, url, strings.NewReader(body),
	)
	check(t, err)

	sent.Header = header

	answer, err := new(http.Client).Do(sent)
	check(t, err)

	defer answer.Body.Close() //nolint:errcheck // a test read it all.

	content, err := io.ReadAll(answer.Body)
	check(t, err)

	return answer.StatusCode, string(content)
}

// One address answers gRPC and REST, with the same data.
func TestServer_GRPCAndREST(t *testing.T) {
	t.Parallel()

	address := start(t)

	conn, err := grpc.NewClient(
		address, grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	check(t, err)

	defer conn.Close() //nolint:errcheck // the test ends.

	answer, err := admin.NewAdministrationServiceClient(conn).GetStation(
		t.Context(), &admin.GetStationRequest{StationId: stationID},
	)
	check(t, err)

	if got := answer.GetStation().GetStationId(); got != stationID {
		t.Errorf("gRPC: station = %q, want %q", got, stationID)
	}

	code, body := request(
		t, http.MethodGet, scheme+address+"/v1/stations/"+stationID, "", nil,
	)
	if code != http.StatusOK ||
		!strings.Contains(body, `"stationId":"CP001"`) {
		t.Errorf("REST: %d %s", code, body)
	}

	code, body = request(
		t, http.MethodGet, scheme+address+"/v1/stations/other", "", nil,
	)
	if code != http.StatusNotFound || !strings.Contains(body, "no such") {
		t.Errorf("REST, unknown station: %d %s", code, body)
	}
}

func TestServer_OpenAPI(t *testing.T) {
	t.Parallel()

	code, body := request(
		t, http.MethodGet, scheme+start(t)+"/openapi.json", "", nil,
	)
	if code != http.StatusOK || body != string(openapi.Document()) {
		t.Errorf("OpenAPI document: %d, %d bytes", code, len(body))
	}
}

// REST gives each event as one line as soon as it is there.
func TestServer_StreamsEvents(t *testing.T) {
	t.Parallel()

	sent, err := http.NewRequestWithContext(
		t.Context(), http.MethodGet,
		scheme+start(t)+"/v1/ocpp16/events", http.NoBody,
	)
	check(t, err)

	answer, err := new(http.Client).Do(sent)
	check(t, err)

	defer answer.Body.Close() //nolint:errcheck // the test ends.

	line, err := bufio.NewReader(answer.Body).ReadString('\n')
	check(t, err)

	if !strings.Contains(line, newEvent) {
		t.Errorf("line = %s, want %s", line, newEvent)
	}
}

// A page of another site cannot use the API through a browser.
func TestServer_RefusesOtherOrigins(t *testing.T) {
	t.Parallel()

	code, _ := request(
		t, http.MethodPost, scheme+start(t)+"/v1/stations", "{}",
		http.Header{"Origin": {"https://example.org"}},
	)
	if code != http.StatusForbidden {
		t.Errorf("status = %d, want %d", code, http.StatusForbidden)
	}
}

// callTool calls the tool GetStation with arguments.
func callTool(
	t *testing.T, session *mcp.ClientSession, arguments string,
) *mcp.CallToolResult {
	t.Helper()

	params := new(mcp.CallToolParams)
	params.Name = "GetStation"
	params.Arguments = json.RawMessage(arguments)

	result, err := session.CallTool(t.Context(), params)
	check(t, err)

	return result
}

// words returns the text of result.
func words(t *testing.T, result *mcp.CallToolResult) string {
	t.Helper()

	for _, content := range result.Content {
		if text, ok := content.(*mcp.TextContent); ok {
			return text.Text
		}
	}

	t.Fatal("the result has no text")

	return ""
}

// connect returns an MCP session with a new server.
func connect(t *testing.T) *mcp.ClientSession {
	t.Helper()

	transport := new(mcp.StreamableClientTransport)
	transport.Endpoint = scheme + start(t) + "/mcp"

	about := new(mcp.Implementation)
	about.Name = "test"

	session, err := mcp.NewClient(about, nil).Connect(
		t.Context(), transport, nil,
	)
	check(t, err)

	t.Cleanup(func() { _ = session.Close() })

	return session
}

func TestServer_ListsTools(t *testing.T) {
	t.Parallel()

	list, err := connect(t).ListTools(t.Context(), nil)
	check(t, err)

	readOnly := map[string]bool{}
	for _, tool := range list.Tools {
		readOnly[tool.Name] = tool.Annotations.ReadOnlyHint
	}

	if !readOnly["GetStation"] || readOnly["ocpp16_Reset"] {
		t.Errorf("read-only tools: %v", readOnly)
	}
}

// A tool call gives the answer of the method, or its error as a result.
func TestServer_CallsTool(t *testing.T) {
	t.Parallel()

	session := connect(t)

	found := callTool(t, session, `{"stationId":"CP001"}`)
	if found.IsError || !strings.Contains(words(t, found), stationID) {
		t.Errorf("GetStation = %+v", found)
	}

	for arguments, want := range map[string]string{
		`{"stationId":"other"}`: "NotFound: no such station",
		`{"unknown":1}`:         "InvalidArgument: ",
	} {
		got := callTool(t, session, arguments)
		if !got.IsError || !strings.HasPrefix(words(t, got), want) {
			t.Errorf("GetStation(%s) = %q, want %q",
				arguments, words(t, got), want)
		}
	}
}

// A client of an older protocol version, without a session, gets an answer.
func TestServer_OlderMCPVersion(t *testing.T) {
	t.Parallel()

	const call = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":` +
		`{"name":"GetStation","arguments":{"stationId":"CP001"}}}`

	code, body := request(
		t, http.MethodPost, scheme+start(t)+"/mcp", call, http.Header{
			"Accept":               {jsonType + ", text/event-stream"},
			"Content-Type":         {jsonType},
			"Mcp-Protocol-Version": {"2025-06-18"},
		},
	)
	if code != http.StatusOK || !strings.Contains(body, stationID) {
		t.Errorf("tools/call: %d %s", code, body)
	}
}

// A connection that ends before it says its protocol disturbs nobody.
func TestServer_ConnectionWithoutProtocol(t *testing.T) {
	t.Parallel()

	address := start(t)

	conn, err := new(net.Dialer).DialContext(t.Context(), network, address)
	check(t, err)
	check(t, conn.Close())

	code, _ := request(
		t, http.MethodGet, scheme+address+"/openapi.json", "", nil,
	)
	if code != http.StatusOK {
		t.Errorf("status = %d, want %d", code, http.StatusOK)
	}
}

// Shutdown cuts a request that does not end in time.
func TestServer_ShutdownCutsStreams(t *testing.T) {
	t.Parallel()

	server := grpc.NewServer()
	events.RegisterEventsServiceServer(server, new(stream))

	served, err := apiserver.New(
		t.Context(), server, slog.New(slog.DiscardHandler),
	)
	check(t, err)

	source, err := new(net.ListenConfig).Listen(t.Context(), network, loopback)
	check(t, err)

	result := make(chan error, oneResult)

	go func() { result <- served.Serve(t.Context(), source) }()

	conn, err := grpc.NewClient(
		source.Addr().String(),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	check(t, err)

	defer conn.Close() //nolint:errcheck // the test ends.

	open, err := events.NewEventsServiceClient(conn).Subscribe(
		t.Context(), new(events.SubscribeRequest),
	)
	check(t, err)

	_, err = open.Recv()
	check(t, err)

	ctx, cancel := context.WithTimeout(t.Context(), shortTime)
	defer cancel()

	check(t, source.Close())
	served.Shutdown(ctx)
	check(t, <-result)

	_, err = open.Recv()
	if err == nil {
		t.Error("the stream is open after Shutdown")
	}
}

// brokenListener fails for a moment once, and then for good.
type brokenListener struct {
	net.Listener

	calls int
}

// errBroken is the fault of a brokenListener.
var errBroken = errors.New("broken")

// momentary is an error that a later call may not have.
type momentary struct{ error }

func (momentary) Temporary() bool { return true }

func (l *brokenListener) Accept() (net.Conn, error) {
	l.calls++
	if l.calls == oneResult {
		return nil, momentary{error: errBroken}
	}

	return nil, errBroken
}

func TestServer_BrokenListener(t *testing.T) {
	t.Parallel()

	const wantCalls = 2

	served, err := apiserver.New(
		t.Context(), grpc.NewServer(), slog.New(slog.DiscardHandler),
	)
	check(t, err)

	defer served.Shutdown(t.Context())

	source := new(brokenListener)

	err = served.Serve(t.Context(), source)
	if !errors.Is(err, errBroken) || source.calls != wantCalls {
		t.Errorf("Serve: %v after %d calls", err, source.calls)
	}
}
