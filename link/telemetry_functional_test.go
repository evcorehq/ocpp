//go:build !unit && !integration

package link

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/evcorehq/ocpp-gateway/queue"
	"github.com/evcorehq/ocpp-gateway/traceparent"
	"github.com/evcorehq/ocppapi/gateway"
	"go.opentelemetry.io/otel/codes"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	// stationTrace is the example of W3C Trace Context section 3.2.
	stationTrace       = "4bf92f3577b34da6a3ce929d0e0e4736"
	stationTraceparent = "00-" + stationTrace + "-00f067aa0ba902b7-01"
	// frameWait is how long the frame of the test waited in the queue.
	frameWait = 2 * time.Second
	twoFrames = 2
	oldest    = 0
)

// record sets the telemetry of the server and returns what it keeps.
func (fix fixture) record() (*tracetest.SpanRecorder, *sdkmetric.ManualReader) {
	spans := tracetest.NewSpanRecorder()
	reader := sdkmetric.NewManualReader()

	fix.server.Telemetry = NewTelemetry(
		sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans)),
		sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)),
	)

	return spans, reader
}

// takeNext settles the next message of the queue and returns the traceparent
// that report got, or "" without an error.
func (fix fixture) takeNext(t *testing.T) string {
	t.Helper()

	delivery, err := fix.server.receive(t.Context())
	if err != nil {
		t.Fatalf("receive: %v", err)
	}

	var reported string

	fix.server.take(t.Context(), delivery, func(
		ctx context.Context, _ queue.Message, _ error,
	) {
		reported = traceparent.FromContext(ctx)
	})

	return reported
}

// The answer to a station goes back in the trace that its message started.
func TestTake_continuesTheTrace(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	spans, _ := fix.record()

	message := connectMsg(station, firstConn, gatewayA, ocpp16)
	message.Traceparent = stationTraceparent
	publishTo(t, fix, message)

	fix.takeNext(t)

	span := spans.Ended()[oldest]
	if got := span.SpanContext().TraceID().String(); got != stationTrace {
		t.Errorf("trace = %s, want %s", got, stationTrace)
	}

	if span.Name() != "handle connect" ||
		span.SpanKind() != trace.SpanKindConsumer {
		t.Errorf("span = %q %v, want the consumer of a Connect",
			span.Name(), span.SpanKind())
	}

	if !slices.Contains(span.Attributes(), stationKey.String(station)) {
		t.Errorf("attributes = %v, want the station", span.Attributes())
	}

	answer := fix.next(t, gatewayA)

	want := traceparent.FromContext(
		trace.ContextWithSpanContext(t.Context(), span.SpanContext()),
	)
	if answer.GetTraceparent() != want {
		t.Errorf("traceparent of the answer = %q, want %q",
			answer.GetTraceparent(), want)
	}
}

// A failed message gives a failed span, and report gets its trace.
func TestTake_failure(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	spans, _ := fix.record()
	fix.engine.err = errBroken

	publishTo(t, fix, connectMsg(station, firstConn, gatewayA, ocpp16))

	if fix.takeNext(t) == "" {
		t.Error("report got no trace")
	}

	if got := spans.Ended()[oldest].Status(); got.Code != codes.Error ||
		got.Description != handlingFailed {
		t.Errorf("status = %v, want %q", got, handlingFailed)
	}
}

// The wait counts from the receipt at the gateway, and never below zero.
func TestTelemetry_waited(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	_, reader := fix.record()
	now := time.Now()

	for _, receivedAt := range []time.Time{
		now.Add(-frameWait), now.Add(frameWait),
	} {
		message := frameMsg(station, firstConn, gatewayA)
		message.GetFrame().ReceivedAt = timestamppb.New(receivedAt)
		fix.server.Telemetry.waited(t.Context(), message, now)
	}

	fix.server.Telemetry.waited(t.Context(), new(gateway.GatewayMessage), now)

	var data metricdata.ResourceMetrics

	err := reader.Collect(t.Context(), &data)
	if err != nil {
		t.Fatal(err)
	}

	waits, ok := data.ScopeMetrics[oldest].Metrics[oldest].
		Data.(metricdata.Histogram[float64])
	if !ok || waits.DataPoints[oldest].Count != twoFrames ||
		waits.DataPoints[oldest].Sum != frameWait.Seconds() {
		t.Errorf("waits = %+v, want 2 s and 0 s", waits)
	}
}

func TestSpanName(t *testing.T) {
	t.Parallel()

	for want, message := range map[string]*gateway.GatewayMessage{
		"handle connect": connectMsg(station, firstConn, gatewayA, ocpp16),
		"handle frame":   frameMsg(station, firstConn, gatewayA),
		"handle closed":  closedMsg(firstConn, gatewayA),

		"handle unknown message": new(gateway.GatewayMessage),
	} {
		if got := spanName(message); got != want {
			t.Errorf("spanName = %q, want %q", got, want)
		}
	}
}
