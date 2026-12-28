package link

import (
	"context"
	"time"

	"github.com/evcorehq/ocpp-gateway/traceparent"
	"github.com/evcorehq/ocppapi/gateway"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/trace"
	tracenoop "go.opentelemetry.io/otel/trace/noop"
)

// scope names this package as the source of its spans and metrics.
const scope = "github.com/evcorehq/ocpp/link"

// The attributes of the spans (docs/adr/0037).
const (
	operatorKey    attribute.Key = "ocpp.operator"
	stationKey     attribute.Key = "ocpp.station_id"
	connectionKey  attribute.Key = "ocpp.connection_id"
	gatewayKey     attribute.Key = "ocpp.gateway_id"
	subprotocolKey attribute.Key = "ocpp.subprotocol"
	refusedKey     attribute.Key = "ocpp.refused.http_status"
)

// handlingFailed is the status of the span of a message whose handling
// failed. The log has the error.
const handlingFailed = "handling failed"

// waitBuckets returns the bucket bounds, in seconds, of the wait in the
// queue: from 5 ms to the 30 seconds after which a station has given up
// (docs/adr/0030 section 2).
//
//nolint:revive // The numbers are the bounds.
func waitBuckets() []float64 {
	return []float64{0.005, 0.01, 0.05, 0.1, 0.25, 0.5, 1, 5, 10, 30}
}

// Telemetry records what a [Hub] does with OpenTelemetry (docs/adr/0037).
// Use [NewTelemetry]. A nil Telemetry records nothing.
type Telemetry struct {
	tracer trace.Tracer
	wait   metric.Float64Histogram
}

// NewTelemetry returns the Telemetry of a [Hub] on the providers of the
// program.
func NewTelemetry(
	tracers trace.TracerProvider,
	meters metric.MeterProvider,
) *Telemetry {
	// Only a bad name or unit gives an error, and these are fixed.
	wait, _ := meters.Meter(scope).Float64Histogram(
		"ocpp.core.queue.wait",
		metric.WithUnit("s"),
		metric.WithDescription("Time from the receipt of a frame at the "+
			"gateway to its handling in the core."),
		metric.WithExplicitBucketBoundaries(waitBuckets()...),
	)

	return &Telemetry{tracer: tracers.Tracer(scope), wait: wait}
}

// telemetry returns the Telemetry of the hub, which is never nil.
func (h *Hub) telemetry() *Telemetry {
	if h.Telemetry == nil {
		return NewTelemetry(
			tracenoop.NewTracerProvider(), metricnoop.NewMeterProvider(),
		)
	}

	return h.Telemetry
}

// start starts the span of a gateway message, in the trace of the gateway.
//
//nolint:ireturn,spancheck // The caller ends the span.
func (t *Telemetry) start(
	ctx context.Context,
	msg *gateway.GatewayMessage,
) (context.Context, trace.Span) {
	return t.tracer.Start(
		traceparent.NewContext(ctx, msg.GetTraceparent()), spanName(msg),
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(
			operatorKey.String(slugOf(msg)),
			stationKey.String(msg.GetStationId()),
			connectionKey.String(msg.GetConnectionId()),
			gatewayKey.String(msg.GetGatewayId()),
			subprotocolKey.String(msg.GetSubprotocol()),
		),
	)
}

// startWork starts the span of work that a core instance posted, in the trace
// of its caller.
//
//nolint:ireturn,spancheck // The caller ends the span.
func (t *Telemetry) startWork(
	ctx context.Context,
	task work,
) (context.Context, trace.Span) {
	return t.tracer.Start(
		traceparent.NewContext(ctx, task.Traceparent), "handle work",
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(
			operatorKey.String(task.Operator),
			stationKey.String(task.StationID),
		),
	)
}

// waited measures how long the frame of msg waited until now. The clocks of
// two hosts can differ, so it never counts less than nothing.
func (t *Telemetry) waited(
	ctx context.Context,
	msg *gateway.GatewayMessage,
	now time.Time,
) {
	receivedAt := msg.GetFrame().GetReceivedAt()
	if receivedAt == nil {
		return
	}

	t.wait.Record(ctx, max(noWait, now.Sub(receivedAt.AsTime()).Seconds()))
}

// noWait is the shortest wait of a frame.
const noWait = 0

// spanName returns the name of the span of msg.
func spanName(msg *gateway.GatewayMessage) string {
	switch msg.GetBody().(type) {
	case *gateway.GatewayMessage_Connect:
		return "handle connect"
	case *gateway.GatewayMessage_Frame:
		return "handle frame"
	case *gateway.GatewayMessage_Closed:
		return "handle closed"
	default:
		return "handle unknown message"
	}
}

// finish ends span, which failed when err is not nil.
func finish(span trace.Span, err error) {
	if err != nil {
		span.SetStatus(codes.Error, handlingFailed)
	}

	span.End()
}
