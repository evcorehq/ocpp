//go:build !unit && !integration

package apiserver_test

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/evcorehq/ocpp/apiserver"
	"github.com/evcorehq/ocppapi/admin"
	"github.com/evcorehq/ocppapi/events"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
)

const (
	// csmsTrace is the example of W3C Trace Context section 3.2.
	csmsTrace       = "4bf92f3577b34da6a3ce929d0e0e4736"
	csmsTraceparent = "00-" + csmsTrace + "-00f067aa0ba902b7-01"
	traceHeader     = "Traceparent"

	getStation = "ocppapi.admin.v1.AdministrationService/GetStation"
	pollEvery  = 5 * time.Millisecond
)

// recorded is a server that keeps its telemetry in memory.
type recorded struct {
	address string
	spans   *tracetest.SpanRecorder
	reader  *sdkmetric.ManualReader
}

func startRecorded(t *testing.T) recorded {
	t.Helper()

	return startWith(t, false)
}

// startWith is startRecorded with or without the payloads.
func startWith(t *testing.T, payloads bool) recorded {
	t.Helper()

	spans := tracetest.NewSpanRecorder()
	reader := sdkmetric.NewManualReader()

	source, err := new(net.ListenConfig).Listen(t.Context(), network, loopback)
	check(t, err)

	served, err := apiserver.New(
		t.Context(), services(), apiserver.OneToken(token, services()),
		slog.New(slog.DiscardHandler),
		apiserver.Telemetry{
			Tracers: sdktrace.NewTracerProvider(
				sdktrace.WithSpanProcessor(spans),
			),
			Meters:   sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)),
			Payloads: payloads,
		},
	)
	check(t, err)

	go func() { _ = served.Serve(context.WithoutCancel(t.Context()), source) }()

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), waitTime)
		defer cancel()

		_ = source.Close()

		served.Shutdown(ctx)
	})

	return recorded{
		address: source.Addr().String(), spans: spans, reader: reader,
	}
}

// span waits for the first ended span called name.
//
//nolint:ireturn // The SDK gives an ended span as an interface.
func (r recorded) span(t *testing.T, name string) sdktrace.ReadOnlySpan {
	t.Helper()

	named := func(span sdktrace.ReadOnlySpan) bool {
		return span.Name() == name
	}
	deadline := time.After(waitTime)

	for {
		ended := r.spans.Ended()
		if index := slices.IndexFunc(ended, named); index >= noIndex {
			return ended[index]
		}

		select {
		case <-deadline:
			t.Fatalf("no span %q", name)
		case <-time.After(pollEvery):
		}
	}
}

// send sends an HTTP request with the trace of the CSMS and secret.
func (r recorded) send(
	t *testing.T, method, path, secret, body string,
) {
	t.Helper()

	message, err := http.NewRequestWithContext(
		t.Context(), method, scheme+r.address+path, strings.NewReader(body),
	)
	check(t, err)

	message.Header.Set(authorization, bearer+secret)
	message.Header.Set(traceHeader, csmsTraceparent)
	message.Header.Set("Content-Type", jsonType)
	message.Header.Set("Accept", "application/json, text/event-stream")

	answer, err := http.DefaultClient.Do(message)
	check(t, err)

	_, _ = io.Copy(io.Discard, answer.Body)
	_ = answer.Body.Close()
}

func traceOf(span sdktrace.ReadOnlySpan) string {
	return span.SpanContext().TraceID().String()
}

// The gRPC call of a REST request and of an MCP tool is part of the trace of
// the CSMS.
func TestTelemetry_continuesTheTraceOfTheCSMS(t *testing.T) {
	t.Parallel()

	const tool = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{` +
		`"name":"GetStation","arguments":{"stationId":"CP001"}}}`

	for name, send := range map[string]func(*testing.T, recorded){
		"REST": func(t *testing.T, server recorded) {
			t.Helper()
			server.send(t, http.MethodGet, stationPath+stationID, token, "")
		},
		"MCP": func(t *testing.T, server recorded) {
			t.Helper()
			server.send(t, http.MethodPost, mcpPath, token, tool)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server := startRecorded(t)
			send(t, server)

			call := server.span(t, getStation)
			if got := traceOf(call); got != csmsTrace {
				t.Errorf("trace of the call = %s, want %s", got, csmsTrace)
			}
		})
	}
}

func TestTelemetry_gRPC(t *testing.T) {
	t.Parallel()

	for secret, continues := range map[string]bool{
		token: true, wrongToken: false,
	} {
		server := startRecorded(t)
		client := admin.NewAdministrationServiceClient(
			dial(t, server.address, secret, insecure.NewCredentials()),
		)

		_, _ = client.GetStation(
			metadata.AppendToOutgoingContext(
				t.Context(), traceHeader, csmsTraceparent,
			),
			&admin.GetStationRequest{StationId: stationID},
		)

		// Without the token the caller cannot choose the trace.
		got := traceOf(server.span(t, getStation))
		if (got == csmsTrace) != continues {
			t.Errorf("token %q: trace = %s", secret, got)
		}
	}
}

// A request without the token gets a span and cannot choose its trace.
func TestTelemetry_untrustedHTTP(t *testing.T) {
	t.Parallel()

	server := startRecorded(t)
	server.send(t, http.MethodGet, stationPath+stationID, wrongToken, "")

	span := server.span(t, "HTTP GET")
	if traceOf(span) == csmsTrace {
		t.Error("a caller without the token chose the trace")
	}

	if !slices.Contains(span.Attributes(),
		attribute.Int("http.response.status_code", http.StatusUnauthorized)) {
		t.Errorf("attributes = %v, want status 401", span.Attributes())
	}
}

// The span of an event stream ends with its first event, while the stream
// stays open.
func TestTelemetry_stream(t *testing.T) {
	t.Parallel()

	server := startRecorded(t)
	conn := dial(t, server.address, token, insecure.NewCredentials())

	follow, err := events.NewEventsServiceClient(conn).Subscribe(
		withToken(t.Context(), token), new(events.SubscribeRequest),
	)
	check(t, err)

	_, err = follow.Recv()
	check(t, err)

	server.span(t, "ocppapi.events.v1.EventsService/Subscribe")
}

// A health check gives a metric and no span. The metrics name no station.
func TestTelemetry_metrics(t *testing.T) {
	t.Parallel()

	server := startRecorded(t)
	conn := dial(t, server.address, token, insecure.NewCredentials())

	checkHealth(t, conn)
	server.send(t, http.MethodGet, stationPath+stationID, token, "")
	server.send(t, "BREW", "/coffee/"+stationID, token, "")
	server.span(t, "HTTP _OTHER")

	metrics := server.metricText(t)

	for _, want := range []string{
		"grpc.health.v1.Health/Check", getStation,
		"http.route=/v1/", "http.route=other",
	} {
		if !strings.Contains(metrics, want) {
			t.Errorf("metrics lack %q: %s", want, metrics)
		}
	}

	if strings.Contains(metrics, stationID) {
		t.Errorf("a metric names a station: %s", metrics)
	}

	for _, span := range server.spans.Ended() {
		if strings.Contains(span.Name(), "Health") {
			t.Error("a health check has a span")
		}
	}
}

func checkHealth(t *testing.T, conn *grpc.ClientConn) {
	t.Helper()

	_, err := healthpb.NewHealthClient(conn).Check(
		t.Context(), new(healthpb.HealthCheckRequest),
	)
	check(t, err)
}

// attributesOf returns the attributes of a duration, one line for each series.
func attributesOf(data metricdata.Aggregation) string {
	durations, ok := data.(metricdata.Histogram[float64])
	if !ok {
		return ""
	}

	var text strings.Builder

	for _, point := range durations.DataPoints {
		text.WriteString(
			point.Attributes.Encoded(attribute.DefaultEncoder()) + "\n",
		)
	}

	return text.String()
}

// metricText returns the attributes of the duration metrics, one line for
// each series.
func (r recorded) metricText(t *testing.T) string {
	t.Helper()

	var data metricdata.ResourceMetrics

	check(t, r.reader.Collect(t.Context(), &data))

	var text strings.Builder

	for _, scope := range data.ScopeMetrics {
		for _, found := range scope.Metrics {
			text.WriteString(attributesOf(found.Data))
		}
	}

	return text.String()
}

// A caller without the API token cannot write its text into the traces.
func TestTelemetry_untrustedPayload(t *testing.T) {
	t.Parallel()

	for secret, want := range map[string]bool{token: true, wrongToken: false} {
		record := startWith(t, true)
		conn := dial(t, record.address, secret, insecure.NewCredentials())

		// The fake service knows no station, so the answer does not matter.
		_, _ = admin.NewAdministrationServiceClient(conn).GetStation(
			t.Context(), &admin.GetStationRequest{StationId: stationID},
		)

		got := strings.Contains(
			textOf(record.span(t, getStation), "ocpp.rpc.request"), stationID,
		)
		if got != want {
			t.Errorf("token %q: span has the request: %t, want %t",
				secret, got, want)
		}
	}
}

// textOf returns the attribute of span called name, or nothing.
func textOf(span sdktrace.ReadOnlySpan, name string) string {
	for _, each := range span.Attributes() {
		if string(each.Key) == name {
			return each.Value.AsString()
		}
	}

	return ""
}
