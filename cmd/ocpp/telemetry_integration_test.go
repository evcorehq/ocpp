//go:build !unit && !functional

package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/hex"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/ocpp/postgres"
	"github.com/evcorehq/ocppapi/gateway"
	deciderpb "github.com/evcorehq/ocppapi/ocpp16/decider"
	"github.com/evcorehq/ocppcore/registry"
	"github.com/evcorehq/ocppqueue/memory"
	"github.com/evcorehq/testkit/testdb"
	collectorpb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	// bootTrace is the example of W3C Trace Context section 3.2.
	bootTrace       = "4bf92f3577b34da6a3ce929d0e0e4736"
	bootTraceparent = "00-" + bootTrace + "-00f067aa0ba902b7-01"
	telemetryNode   = "gateway-1"
	endpointSetting = "OCPP_TELEMETRY_ENDPOINT"

	// secretTag and secretPassword must appear in no span, metric or log.
	secretTag = "SECRETTAG01"
	//nolint:gosec // The test looks for it.
	secretPassword = "Basic U0VDUkVUUEFTU1dPUkQ="

	bootFrame = `[2,"boot-1","BootNotification",` +
		`{"chargePointVendor":"VendorX","chargePointModel":"SingleSocket"}]`
	authorizeFrame = `[2,"auth-1","Authorize",{"idTag":"` + secretTag + `"}]`
)

// awayCSMS is a Decider that answers no question, and writes the idTag in its
// error. It keeps the traceparent of each call.
type awayCSMS struct {
	deciderpb.UnimplementedDeciderServiceServer

	traces chan string
}

func (c awayCSMS) BootNotification(
	ctx context.Context, _ *deciderpb.BootNotificationRequest,
) (*deciderpb.BootNotificationResponse, error) {
	c.traces <- strings.Join(
		metadata.ValueFromIncomingContext(ctx, "traceparent"), ",",
	)

	//nolint:wrapcheck // a service returns a status as it is.
	return nil, status.Error(codes.Unavailable, "database of the CSMS away")
}

func (awayCSMS) Authorize(
	context.Context, *deciderpb.AuthorizeRequest,
) (*deciderpb.AuthorizeResponse, error) {
	//nolint:wrapcheck // a service returns a status as it is.
	return nil, status.Error(codes.Internal, "cannot read "+secretTag)
}

// startCSMS serves csms and returns its address.
func startCSMS(t *testing.T, csms awayCSMS) string {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", anyPort)
	if err != nil {
		t.Fatal(err)
	}

	server := grpc.NewServer()
	deciderpb.RegisterDeciderServiceServer(server, csms)

	go func() { _ = server.Serve(listener) }()

	t.Cleanup(server.Stop)

	return listener.Addr().String()
}

// otlpCollector keeps what the core sends: the body of every request, and the
// names of the spans of each trace.
type otlpCollector struct {
	spans map[string][]string
	all   bytes.Buffer
	mu    sync.Mutex
}

func (c *otlpCollector) ServeHTTP(
	writer http.ResponseWriter, request *http.Request,
) {
	body, _ := io.ReadAll(request.Body)

	c.mu.Lock()
	defer c.mu.Unlock()

	_, _ = c.all.Write(body)

	if request.URL.Path == "/v1/traces" {
		c.keep(body)
	}

	writer.WriteHeader(http.StatusOK)
}

// keep reads the spans of an export request.
func (c *otlpCollector) keep(body []byte) {
	var export collectorpb.ExportTraceServiceRequest

	err := proto.Unmarshal(body, &export)
	if err != nil {
		return
	}

	for _, resource := range export.GetResourceSpans() {
		for _, scoped := range resource.GetScopeSpans() {
			for _, span := range scoped.GetSpans() {
				id := hex.EncodeToString(span.GetTraceId())
				c.spans[id] = append(c.spans[id], span.GetName())
			}
		}
	}
}

// station plays the gateway node of one station on the queue.
type queuedStation struct {
	node testNode
}

// newQueuedStation registers the station and opens the gateway end.
func newQueuedStation(
	t *testing.T, database *sql.DB, broker *memory.Broker,
) queuedStation {
	t.Helper()

	err := postgres.NewStations(database, operator.DefaultID).Create(
		t.Context(), registry.New(restartStation),
	)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	return queuedStation{
		node: testNode{queue: broker.Open(), id: telemetryNode},
	}
}

// send publishes message, and returns the answer of the core.
func (s queuedStation) send(
	t *testing.T, message *gateway.GatewayMessage,
) *gateway.CoreMessage {
	t.Helper()

	message.StationId = restartStation
	message.ConnectionId = restartConnection

	s.node.publish(t, message)

	return s.node.receive(t)
}

// call sends a CALL in the trace that traceparent names.
func (s queuedStation) call(
	t *testing.T, traceparent, text string,
) *gateway.CoreMessage {
	t.Helper()

	//nolint:exhaustruct_v5 // send sets the other fields
	return s.send(t, &gateway.GatewayMessage{
		Traceparent: traceparent,
		Subprotocol: restartVersion,
		Body: &gateway.GatewayMessage_Frame{Frame: &gateway.Frame{
			Data: []byte(text), ReceivedAt: timestamppb.Now(),
		}},
	})
}

// startRun runs the core on database and broker with config until the function
// it returns is called. That one returns the log. startRun also returns the
// address of the APIs.
func startRun(
	t *testing.T,
	database *sql.DB,
	broker *memory.Broker,
	config map[string]string,
) (string, func() string) {
	t.Helper()

	config[queueURLSetting] = queueServer

	return startRunWith(t, database, opener(broker), config)
}

// startRunWith is startRun with the queue that open opens.
func startRunWith(
	t *testing.T,
	database *sql.DB,
	open openQueue,
	config map[string]string,
) (string, func() string) {
	t.Helper()

	logs, stop := startRunLogs(t, database, open, config)

	return apiAddress(logs.String()), stop
}

// startRunLogs is startRunWith that returns the log while the core runs.
func startRunLogs(
	t *testing.T,
	database *sql.DB,
	open openQueue,
	config map[string]string,
) (*readyWriter, func() string) {
	t.Helper()

	config[databaseURLSetting] = databaseURLOf(t, database)
	config[apiAddressSetting] = anyPort
	config["OCPP_API_TOKEN"] = apiToken

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, oneResult)
	logs := &readyWriter{
		ready: make(chan struct{}),
		logs:  bytes.Buffer{},
		mu:    sync.Mutex{},
		once:  sync.Once{},
	}

	t.Cleanup(cancel)

	go func() { done <- run(ctx, env(config), logs, open) }()

	select {
	case <-logs.ready:
	case <-time.After(startTimeout):
		t.Fatalf("core not ready; logs %q", logs)
	}

	return logs, func() string {
		cancel()

		err := <-done
		if err != nil {
			t.Errorf("run: %v", err)
		}

		return logs.String()
	}
}

// bootAndAuthorize connects the station and sends two CALLs.
func bootAndAuthorize(
	t *testing.T, database *sql.DB, broker *memory.Broker,
) {
	t.Helper()

	station := newQueuedStation(t, database, broker)

	offer := new(gateway.Connect)
	offer.Subprotocols = []string{restartVersion}
	offer.Authorization = secretPassword

	//nolint:exhaustruct_v5 // send sets the other fields
	station.send(t, &gateway.GatewayMessage{
		Traceparent: "",
		Body:        &gateway.GatewayMessage_Connect{Connect: offer},
	})

	answer := station.call(t, bootTraceparent, bootFrame)
	if !strings.Contains(answer.GetTraceparent(), bootTrace) {
		t.Errorf("traceparent of the answer = %q, want trace %s",
			answer.GetTraceparent(), bootTrace)
	}

	station.call(t, "", authorizeFrame)
}

// One BootNotification is one trace: from the gateway, through the core, its
// queries and the Decider, and back. The Decider that is away gives one
// warning with that trace. Nothing holds an idTag or a password.
func TestRun_Telemetry(t *testing.T) {
	t.Parallel()

	database := testdb.Pool(t)
	broker := memory.NewBroker()
	csms := awayCSMS{
		UnimplementedDeciderServiceServer: deciderpb.
			UnimplementedDeciderServiceServer{},
		traces: make(chan string, oneResult),
	}
	collector := &otlpCollector{
		spans: map[string][]string{}, all: bytes.Buffer{}, mu: sync.Mutex{},
	}

	server := httptest.NewServer(collector)
	defer server.Close()

	_, stop := startRun(t, database, broker, map[string]string{
		deciderSetting:   startCSMS(t, csms),
		endpointSetting:  server.URL,
		"OCPP_LOG_LEVEL": "debug",
	})

	bootAndAuthorize(t, database, broker)

	if got := <-csms.traces; !strings.Contains(got, bootTrace) {
		t.Errorf("traceparent of the Decider = %q, want %s", got, bootTrace)
	}

	logs := stop()

	collector.mu.Lock()
	defer collector.mu.Unlock()

	wantSpans(t, collector.spans[bootTrace])
	wantWarning(t, logs)

	for _, secret := range []string{secretTag, secretPassword} {
		if strings.Contains(logs+collector.all.String(), secret) {
			t.Errorf("the telemetry holds %q", secret)
		}
	}
}

// With the setting, the traces hold the payloads and the arguments of the
// queries. The password that a CSMS sets, and the one that a station sends,
// stay out. So does everything from the log.
func TestRun_TelemetryPayloads(t *testing.T) {
	t.Parallel()

	database := testdb.Pool(t)
	broker := memory.NewBroker()
	collector := &otlpCollector{
		spans: map[string][]string{}, all: bytes.Buffer{}, mu: sync.Mutex{},
	}

	server := httptest.NewServer(collector)
	defer server.Close()

	_, stop := startRun(t, database, broker, map[string]string{
		endpointSetting:           server.URL,
		"OCPP_TELEMETRY_PAYLOADS": "true",
		"OCPP_LOG_LEVEL":          "debug",
	})

	bootAndAuthorize(t, database, broker)

	logs := stop()

	collector.mu.Lock()
	defer collector.mu.Unlock()

	sent := collector.all.String()
	for _, want := range []string{
		`{"idTag":"` + secretTag + `"}`, "db.query.parameter.0",
	} {
		if !strings.Contains(sent, want) {
			t.Errorf("the traces have no %s", want)
		}
	}

	if strings.Contains(sent+logs, secretPassword) {
		t.Error("the telemetry holds the password")
	}

	if strings.Contains(logs, secretTag) ||
		!strings.Contains(logs, "the traces hold payloads") {
		t.Errorf("log = %s, want the warning and no idTag", logs)
	}
}

// wantSpans checks the spans of the BootNotification.
func wantSpans(t *testing.T, names []string) {
	t.Helper()

	for _, want := range []string{
		"handle frame",
		"ocppapi.ocpp16.decider.v1.DeciderService/BootNotification",
		"SQL AddEventOnce",
	} {
		if !slices.Contains(names, want) {
			t.Errorf("spans of the trace = %q, want %q", names, want)
		}
	}
}

// wantWarning checks the log line of the Decider that is away.
func wantWarning(t *testing.T, logs string) {
	t.Helper()

	var found int

	for line := range strings.Lines(logs) {
		if strings.Contains(line, bootTrace) &&
			strings.Contains(line, `"decider gave no answer"`) &&
			strings.Contains(line, `"action":"BootNotification"`) &&
			strings.Contains(line, `"error":"Unavailable"`) &&
			strings.Contains(line, restartConnection) {
			found++
		}
	}

	if found != oneResult {
		t.Errorf("warnings = %d, want 1: %s", found, logs)
	}
}

// A collector that is away stops neither the station nor the stop of the core.
func TestRun_CollectorAway(t *testing.T) {
	t.Parallel()

	const bound = 15 * time.Second

	database := testdb.Pool(t)
	broker := memory.NewBroker()
	_, stop := startRun(t, database, broker, map[string]string{
		endpointSetting: "http://127.0.0.1:1",
	})

	bootAndAuthorize(t, database, broker)

	start := time.Now()

	stop()

	if took := time.Since(start); took > bound {
		t.Errorf("the stop took %v, want less than %v", took, bound)
	}
}
