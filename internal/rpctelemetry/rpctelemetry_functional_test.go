//go:build !unit && !integration

package rpctelemetry_test

import (
	"context"
	"net"
	"slices"
	"strings"
	"testing"

	"github.com/evcorehq/ocpp/internal/rpctelemetry"
	"github.com/evcorehq/ocppapi/admin"
	"go.opentelemetry.io/otel/attribute"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

// personal stands for data of a driver in the text of an error.
const personal = "DEADBEEF"

// oneFailure is the buffer for the failure of one call.
const oneFailure = 1

// service refuses each call, except CreateStation.
type service struct {
	admin.UnimplementedAdministrationServiceServer
}

func (service) GetStation(
	context.Context, *admin.GetStationRequest,
) (*admin.GetStationResponse, error) {
	//nolint:wrapcheck // a service returns a status as it is.
	return nil, status.Error(codes.NotFound, "no "+personal)
}

// CreateStation answers with a password, as it does when it makes one.
func (service) CreateStation(
	context.Context, *admin.CreateStationRequest,
) (*admin.CreateStationResponse, error) {
	response := new(admin.CreateStationResponse)
	response.BasicAuthPassword = new(personal)

	return response, nil
}

// failure is what UnaryClient tells of a failed call.
type failure struct {
	method string
	code   codes.Code
}

// dial serves a service with calls, and returns a client that records its calls
// too and puts each failure on failures.
func dial(
	t *testing.T, calls *rpctelemetry.Recorder, failures chan<- failure,
) *grpc.ClientConn {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(
		t.Context(), "tcp", "127.0.0.1:0",
	)
	if err != nil {
		t.Fatal(err)
	}

	server := grpc.NewServer(grpc.UnaryInterceptor(calls.UnaryServer(
		func(context.Context) bool { return true },
	)))
	admin.RegisterAdministrationServiceServer(server, new(service))

	go func() { _ = server.Serve(listener) }()

	t.Cleanup(server.Stop)

	conn, err := grpc.NewClient(
		listener.Addr().String(),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithUnaryInterceptor(calls.UnaryClient(func(
			_ context.Context, method string, code codes.Code,
		) {
			failures <- failure{method: method, code: code}
		})),
	)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	return conn
}

// The span of the server is a child of the span of the client. No span holds
// the text of the error.
func TestRecorder_clientToServer(t *testing.T) {
	t.Parallel()

	spans := tracetest.NewSpanRecorder()
	calls := rpctelemetry.New(
		sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans)),
		metricnoop.NewMeterProvider(),
		false,
	)
	failures := make(chan failure, oneFailure)

	_, err := admin.NewAdministrationServiceClient(
		dial(t, calls, failures),
	).GetStation(t.Context(), new(admin.GetStationRequest))
	if status.Code(err) != codes.NotFound {
		t.Fatalf("GetStation: %v, want NotFound", err)
	}

	want := failure{method: "GetStation", code: codes.NotFound}
	if got := <-failures; got != want {
		t.Errorf("failure = %v, want %v", got, want)
	}

	checkSpans(t, spans.Ended())
}

func checkSpans(t *testing.T, ended []sdktrace.ReadOnlySpan) {
	t.Helper()

	kinds := map[trace.SpanKind]sdktrace.ReadOnlySpan{}

	for _, span := range ended {
		kinds[span.SpanKind()] = span

		if strings.Contains(span.Status().Description, personal) {
			t.Errorf("status = %v, want no text of the error", span.Status())
		}
	}

	client, server := kinds[trace.SpanKindClient], kinds[trace.SpanKindServer]
	if client == nil || server == nil {
		t.Fatalf("spans = %v, want one of the client and one of the server",
			ended)
	}

	if server.Parent().SpanID() != client.SpanContext().SpanID() {
		t.Error("the span of the server is no child of the client")
	}
}

// The spans hold the request and the answer only when the operator asks for
// them, and never the password in them.
func TestRecorder_payloads(t *testing.T) {
	t.Parallel()

	masked := []attribute.KeyValue{
		attribute.String("ocpp.rpc.request",
			`{"basicAuthPassword":"***","stationId":"CP001"}`),
		attribute.String("ocpp.rpc.response", `{"basicAuthPassword":"***"}`),
	}

	for _, span := range createStation(t, true) {
		if got := payloadsOf(span); !slices.Equal(got, masked) {
			t.Errorf("payloads = %v, want %v", got, masked)
		}
	}

	for _, span := range createStation(t, false) {
		if got := payloadsOf(span); got != nil {
			t.Errorf("payloads = %v, want none", got)
		}
	}
}

// payloadsOf returns the request and the answer that span holds.
func payloadsOf(span sdktrace.ReadOnlySpan) []attribute.KeyValue {
	var payloads []attribute.KeyValue

	for _, held := range span.Attributes() {
		if held.Key == "ocpp.rpc.request" || held.Key == "ocpp.rpc.response" {
			payloads = append(payloads, held)
		}
	}

	return payloads
}

// createStation sends a password in a CreateStation, and returns the spans of
// the client and the server.
func createStation(t *testing.T, payloads bool) []sdktrace.ReadOnlySpan {
	t.Helper()

	spans := tracetest.NewSpanRecorder()
	calls := rpctelemetry.New(
		sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans)),
		metricnoop.NewMeterProvider(),
		payloads,
	)

	request := new(admin.CreateStationRequest)
	request.StationId = "CP001"
	request.BasicAuthPassword = new(personal)

	_, err := admin.NewAdministrationServiceClient(
		dial(t, calls, make(chan failure, oneFailure)),
	).CreateStation(t.Context(), request)
	if err != nil {
		t.Fatalf("CreateStation: %v", err)
	}

	return spans.Ended()
}
