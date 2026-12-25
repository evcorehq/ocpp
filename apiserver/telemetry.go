package apiserver

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/evcorehq/ocpp-gateway/traceparent"
	"github.com/evcorehq/ocpp/internal/rpctelemetry"
	"go.opentelemetry.io/otel/attribute"
	otelcodes "go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/trace"
	tracenoop "go.opentelemetry.io/otel/trace/noop"
	"google.golang.org/grpc/metadata"
)

// scope names this package as the source of its spans and metrics.
const scope = "github.com/evcorehq/ocpp/apiserver"

// The attributes of an HTTP request (OpenTelemetry semantic conventions).
const (
	methodKey attribute.Key = "http.request.method"
	routeKey  attribute.Key = "http.route"
	statusKey attribute.Key = "http.response.status_code"

	// otherMethod stands for a method that HTTP does not define, so a
	// client cannot make up metrics.
	otherMethod = "_OTHER"
	// otherRoute stands for a path that the server does not serve.
	otherRoute = "other"
)

// Telemetry holds the OpenTelemetry providers of the program (docs/adr/0037).
// A nil provider records nothing.
type Telemetry struct {
	Tracers trace.TracerProvider
	Meters  metric.MeterProvider
	// Payloads adds each request and answer to its span. Passwords, tokens and
	// keys show as "***" (docs/adr/0038).
	Payloads bool
}

// orNone returns t with a provider that records nothing in place of nil.
func (t Telemetry) orNone() Telemetry {
	if t.Tracers == nil {
		t.Tracers = tracenoop.NewTracerProvider()
	}

	if t.Meters == nil {
		t.Meters = metricnoop.NewMeterProvider()
	}

	return t
}

// webRecorder records the HTTP requests: a span and a duration for each.
type webRecorder struct {
	tracer   trace.Tracer
	duration metric.Float64Histogram
	access   authenticator
}

func newWebRecorder(telemetry Telemetry, access authenticator) webRecorder {
	// Only a bad name or unit gives an error, and these are fixed.
	duration, _ := telemetry.Meters.Meter(scope).Float64Histogram(
		"http.server.request.duration",
		metric.WithUnit("s"),
		metric.WithDescription("Duration of an HTTP request to the APIs."),
		metric.WithExplicitBucketBoundaries(rpctelemetry.Buckets()...),
	)

	return webRecorder{
		tracer:   telemetry.Tracers.Tracer(scope),
		duration: duration,
		access:   access,
	}
}

// handler records each request that next answers, until the header of the
// answer: an event stream stays open for weeks. The span names no path, which
// can hold an idTag.
//
// It writes the trace to the header of the request, so REST and MCP pass it on
// to the gRPC server.
func (w webRecorder) handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(
		writer http.ResponseWriter, request *http.Request,
	) {
		var caller string
		if w.access.accepts(request.Header.Get("Authorization")) {
			caller = request.Header.Get(rpctelemetry.Key)
		}

		attributes := []attribute.KeyValue{
			methodKey.String(knownMethod(request.Method)),
			routeKey.String(routeOf(request.URL.Path)),
		}

		ctx, span := w.start(
			traceparent.NewContext(request.Context(), caller),
			knownMethod(request.Method), attributes,
		)

		request = request.Clone(ctx)
		request.Header.Set(rpctelemetry.Key, traceparent.FromContext(ctx))

		start := time.Now()
		answer := &recordedAnswer{
			ResponseWriter: writer,
			record: func(status int) {
				w.duration.Record(ctx, time.Since(start).Seconds(),
					metric.WithAttributes(attributes...),
					metric.WithAttributes(statusKey.Int(status)))
				endWeb(span, status)
			},
			once: sync.Once{},
		}

		next.ServeHTTP(answer, request)
		// An empty answer has no WriteHeader: net/http sends 200.
		answer.answered(http.StatusOK)
	})
}

// start starts the span of a request.
//
//nolint:ireturn,spancheck // The answer ends the span.
func (w webRecorder) start(
	ctx context.Context,
	method string,
	attributes []attribute.KeyValue,
) (context.Context, trace.Span) {
	return w.tracer.Start(ctx, "HTTP "+method,
		trace.WithSpanKind(trace.SpanKindServer),
		trace.WithAttributes(attributes...),
	)
}

// endWeb ends the span of a request that got status.
func endWeb(span trace.Span, status int) {
	span.SetAttributes(statusKey.Int(status))

	if status >= http.StatusInternalServerError {
		span.SetStatus(otelcodes.Error, http.StatusText(status))
	}

	span.End()
}

// knownMethod returns method, or otherMethod for one that the APIs do not
// serve.
func knownMethod(method string) string {
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch,
		http.MethodDelete, http.MethodHead, http.MethodOptions:
		return method
	default:
		return otherMethod
	}
}

// recordedAnswer records the status of an answer once, with its header.
type recordedAnswer struct {
	http.ResponseWriter

	record func(status int)
	once   sync.Once
}

// WriteHeader implements [http.ResponseWriter].
func (a *recordedAnswer) WriteHeader(status int) {
	a.answered(status)
	a.ResponseWriter.WriteHeader(status)
}

// Write implements [http.ResponseWriter].
func (a *recordedAnswer) Write(data []byte) (int, error) {
	a.answered(http.StatusOK)

	//nolint:wrapcheck // The handler needs the error as it is.
	return a.ResponseWriter.Write(data)
}

// Unwrap gives [http.ResponseController] the writer of the server.
func (a *recordedAnswer) Unwrap() http.ResponseWriter {
	return a.ResponseWriter
}

// answered records status, once.
func (a *recordedAnswer) answered(status int) {
	a.once.Do(func() { a.record(status) })
}

// traceMetadata returns the gRPC metadata with the trace that header names.
func traceMetadata(header http.Header) metadata.MD {
	value := header.Get(rpctelemetry.Key)
	if value == "" {
		return nil
	}

	return metadata.Pairs(rpctelemetry.Key, value)
}

// withTrace adds the trace that header names to the metadata of a call.
func withTrace(ctx context.Context, header http.Header) context.Context {
	value := header.Get(rpctelemetry.Key)
	if value == "" {
		return ctx
	}

	return metadata.AppendToOutgoingContext(ctx, rpctelemetry.Key, value)
}
