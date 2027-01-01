//go:build !unit && !integration

package apiserver_test

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/evcorehq/ocpp/apiserver"
	"github.com/evcorehq/ocppapi/admin"
	"github.com/evcorehq/ocppapi/events"
	"github.com/evcorehq/ocppapi/openapi"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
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
	noIndex   = 0
	// token is the token of the API.
	token = "0123456789abcdef0123456789abcdef"
	// wrongToken is the token of nobody.
	wrongToken = "wrong"
	// bearer starts an Authorization header.
	bearer = "Bearer "
	// authorization is the header with the token.
	authorization = "Authorization"
	stationPath   = "/v1/stations/"
	mcpPath       = "/mcp"
	// stationTool is the name of an MCP tool.
	stationTool = "GetStation"
	openAPIPath = "/openapi.json"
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

// services returns the two services and the health service.
func services() *apiserver.Services {
	server := new(apiserver.Services)
	admin.RegisterAdministrationServiceServer(server, new(station))
	events.RegisterEventsServiceServer(server, new(stream))
	healthpb.RegisterHealthServer(server, health.NewServer())

	return server
}

// dial returns a gRPC connection to address that sends token.
func dial(
	t *testing.T, address, token string,
	security credentials.TransportCredentials,
) *grpc.ClientConn {
	t.Helper()

	conn, err := grpc.NewClient(
		address,
		grpc.WithTransportCredentials(security),
		grpc.WithUnaryInterceptor(func(
			ctx context.Context, method string, request, reply any,
			conn *grpc.ClientConn, invoke grpc.UnaryInvoker,
			options ...grpc.CallOption,
		) error {
			return invoke(
				withToken(ctx, token), method, request, reply, conn, options...,
			)
		}),
	)
	check(t, err)

	t.Cleanup(func() { _ = conn.Close() })

	return conn
}

// withToken adds token to the metadata of a call.
func withToken(ctx context.Context, token string) context.Context {
	if token == "" {
		return ctx
	}

	return metadata.AppendToOutgoingContext(
		ctx, authorization, bearer+token,
	)
}

// listen returns a listener on a free port of this machine.
func listen(tb testing.TB) net.Listener {
	tb.Helper()

	source, err := new(net.ListenConfig).Listen(tb.Context(), network, loopback)
	check(tb, err)

	return source
}

// start serves the services and returns the address.
func start(t *testing.T) string {
	t.Helper()

	return startOn(t, listen(t))
}

// startOn serves the services on source and returns the address.
func startOn(t *testing.T, source net.Listener) string {
	t.Helper()

	return serveOn(
		t, source, services(), apiserver.OneToken(token, services()),
	)
}

// serveOn serves all on source, to the clients that access knows, and returns
// the address.
func serveOn(
	tb testing.TB, source net.Listener,
	all *apiserver.Services, access apiserver.Access,
) string {
	tb.Helper()

	return serveAndLog(tb, source, all, access, slog.New(slog.DiscardHandler))
}

// serveAndLog is serveOn with a logger.
func serveAndLog(
	tb testing.TB, source net.Listener,
	all *apiserver.Services, access apiserver.Access, logger *slog.Logger,
) string {
	tb.Helper()

	ctx := tb.Context()

	served, err := apiserver.New(
		ctx, all, access, logger,
		apiserver.Telemetry{
			Tracers: nil, Meters: nil, Payloads: false,
		},
	)
	check(tb, err)

	result := make(chan error, oneResult)

	go func() { result <- served.Serve(ctx, source) }()

	tb.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), waitTime)
		defer cancel()

		_ = source.Close()

		served.Shutdown(ctx)
		check(tb, ctx.Err())
		check(tb, <-result)
	})

	return source.Addr().String()
}

func check(tb testing.TB, err error) {
	tb.Helper()

	if err != nil {
		tb.Fatal(err)
	}
}

// request sends an HTTP request with the token and returns the status and the
// body.
func request(
	t *testing.T, method, url, body string, header http.Header,
) (int, string) {
	t.Helper()

	all := http.Header{authorization: {bearer + token}}
	maps.Copy(all, header)

	return send(t, new(http.Client), method, url, body, all)
}

// send sends an HTTP request and returns the status and the body.
func send(
	t *testing.T, client *http.Client, method, url, body string,
	header http.Header,
) (int, string) {
	t.Helper()

	sent, err := http.NewRequestWithContext(
		t.Context(), method, url, strings.NewReader(body),
	)
	check(t, err)

	sent.Header = header

	answer, err := client.Do(sent)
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

	conn := dial(t, address, token, insecure.NewCredentials())

	answer, err := admin.NewAdministrationServiceClient(conn).GetStation(
		t.Context(), &admin.GetStationRequest{StationId: stationID},
	)
	check(t, err)

	if got := answer.GetStation().GetStationId(); got != stationID {
		t.Errorf("gRPC: station = %q, want %q", got, stationID)
	}

	code, body := request(
		t, http.MethodGet, scheme+address+stationPath+stationID, "", nil,
	)
	if code != http.StatusOK ||
		!strings.Contains(body, `"stationId":"CP001"`) {
		t.Errorf("REST: %d %s", code, body)
	}

	code, body = request(
		t, http.MethodGet, scheme+address+stationPath+"other", "", nil,
	)
	if code != http.StatusNotFound || !strings.Contains(body, "no such") {
		t.Errorf("REST, unknown station: %d %s", code, body)
	}
}

// wrongTokens are the tokens that the API refuses.
func wrongTokens() []string {
	return []string{"", wrongToken, token + "0", strings.ToUpper(token)}
}

// A gRPC call needs the token, also a call that opens a stream.
func TestServer_GRPCNeedsToken(t *testing.T) {
	t.Parallel()

	address := start(t)

	for _, wrong := range wrongTokens() {
		conn := dial(t, address, wrong, insecure.NewCredentials())

		_, err := admin.NewAdministrationServiceClient(conn).GetStation(
			t.Context(), &admin.GetStationRequest{StationId: stationID},
		)
		if status.Code(err) != codes.Unauthenticated {
			t.Errorf("GetStation with %q: %v", wrong, err)
		}

		open, err := events.NewEventsServiceClient(conn).Subscribe(
			withToken(t.Context(), wrong), new(events.SubscribeRequest),
		)
		check(t, err)

		_, err = open.Recv()
		if status.Code(err) != codes.Unauthenticated {
			t.Errorf("Subscribe with %q: %v", wrong, err)
		}
	}
}

// REST and MCP need the token, for every path.
func TestServer_HTTPNeedsToken(t *testing.T) {
	t.Parallel()

	address := start(t)

	paths := []string{stationPath + stationID, mcpPath, openAPIPath, "/other"}
	headers := make([]string, noIndex, len(paths)+len(wrongTokens()))
	headers = append(headers, "", token, "Basic "+token)

	for _, wrong := range wrongTokens() {
		headers = append(headers, bearer+wrong)
	}

	for _, path := range paths {
		for _, header := range headers {
			code, _ := send(
				t, new(http.Client), http.MethodGet, scheme+address+path, "",
				http.Header{authorization: {header}},
			)
			if code != http.StatusUnauthorized {
				t.Errorf("%s with %q: status %d", path, header, code)
			}
		}
	}
}

// A health check knows no token.
func TestServer_HealthNeedsNoToken(t *testing.T) {
	t.Parallel()

	conn := dial(t, start(t), "", insecure.NewCredentials())

	answer, err := healthpb.NewHealthClient(conn).Check(
		t.Context(), new(healthpb.HealthCheckRequest),
	)
	check(t, err)

	if answer.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		t.Errorf("status = %s", answer.GetStatus())
	}

	// The server reads the message of a call without a token too.
	_, err = healthpb.NewHealthClient(conn).Check(
		t.Context(), &healthpb.HealthCheckRequest{Service: "unknown"},
	)
	if status.Code(err) != codes.NotFound {
		t.Errorf("unknown service: %v, want %s", err, codes.NotFound)
	}
}

// With TLS, one address still answers gRPC and REST. An HTTP client that
// also offers HTTP/2 gets HTTP/1.1.
func TestServer_TLS(t *testing.T) {
	t.Parallel()

	// httptest has a certificate for example.com, and a client for it.
	web := httptest.NewTLSServer(http.NotFoundHandler())
	t.Cleanup(web.Close)

	certificate := &web.TLS.Certificates[noIndex]

	address := startOn(t, tls.NewListener(
		listen(t), apiserver.TLSConfig(*certificate),
	))

	roots := x509.NewCertPool()
	roots.AddCert(web.Certificate())

	conn := dial(t, address, token, credentials.NewClientTLSFromCert(roots, ""))

	_, err := admin.NewAdministrationServiceClient(conn).GetStation(
		t.Context(), &admin.GetStationRequest{StationId: stationID},
	)
	check(t, err)

	transport := new(http.Transport)
	transport.ForceAttemptHTTP2 = true
	transport.TLSClientConfig = new(tls.Config)
	transport.TLSClientConfig.RootCAs = roots

	client := new(http.Client)
	client.Transport = transport

	code, body := send(
		t, client, http.MethodGet, "https://"+address+stationPath+stationID,
		"", http.Header{authorization: {bearer + token}},
	)
	if code != http.StatusOK {
		t.Errorf("REST: %d %s", code, body)
	}
}

func TestServer_OpenAPI(t *testing.T) {
	t.Parallel()

	code, body := request(
		t, http.MethodGet, scheme+start(t)+openAPIPath, "", nil,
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
		scheme+start(t)+"/v1/events", http.NoBody,
	)
	check(t, err)

	sent.Header.Set(authorization, bearer+token)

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
	params.Name = stationTool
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

// tokenTransport sends the token with each request.
type tokenTransport struct{ token string }

func (transport tokenTransport) RoundTrip(
	sent *http.Request,
) (*http.Response, error) {
	sent = sent.Clone(sent.Context())
	sent.Header.Set(authorization, bearer+transport.token)

	//nolint:wrapcheck // a RoundTripper returns the error as it is.
	return http.DefaultTransport.RoundTrip(sent)
}

// connect returns an MCP session with a new server.
func connect(t *testing.T) *mcp.ClientSession {
	t.Helper()

	return connectAs(t, start(t), token)
}

// connectAs returns an MCP session with the server at address, for the client
// with the token.
func connectAs(t *testing.T, address, given string) *mcp.ClientSession {
	t.Helper()

	transport := new(mcp.StreamableClientTransport)
	transport.Endpoint = scheme + address + mcpPath
	transport.HTTPClient = new(http.Client)
	transport.HTTPClient.Transport = tokenTransport{token: given}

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

	for name, want := range map[string]bool{
		stationTool: true,
		"Reset":     false,
		"GetState":  true,
	} {
		got, listed := readOnly[name]
		if !listed || got != want {
			t.Errorf("tool %s: listed %t, read-only %t; want read-only %t",
				name, listed, got, want)
		}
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
		t, http.MethodPost, scheme+start(t)+mcpPath, call, http.Header{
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
		t, http.MethodGet, scheme+address+openAPIPath, "", nil,
	)
	if code != http.StatusOK {
		t.Errorf("status = %d, want %d", code, http.StatusOK)
	}
}

// Shutdown cuts a request that does not end in time.
func TestServer_ShutdownCutsStreams(t *testing.T) {
	t.Parallel()

	served, err := apiserver.New(
		t.Context(), services(), apiserver.OneToken(token, services()),
		slog.New(slog.DiscardHandler),
		apiserver.Telemetry{
			Tracers: nil, Meters: nil, Payloads: false,
		},
	)
	check(t, err)

	source := listen(t)

	result := make(chan error, oneResult)

	go func() { result <- served.Serve(t.Context(), source) }()

	conn := dial(t, source.Addr().String(), token, insecure.NewCredentials())

	open, err := events.NewEventsServiceClient(conn).Subscribe(
		withToken(t.Context(), token), new(events.SubscribeRequest),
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
		t.Context(), services(), apiserver.OneToken(token, services()),
		slog.New(slog.DiscardHandler),
		apiserver.Telemetry{
			Tracers: nil, Meters: nil, Payloads: false,
		},
	)
	check(t, err)

	defer served.Shutdown(t.Context())

	source := new(brokenListener)

	err = served.Serve(t.Context(), source)
	if !errors.Is(err, errBroken) || source.calls != wantCalls {
		t.Errorf("Serve: %v after %d calls", err, source.calls)
	}
}
