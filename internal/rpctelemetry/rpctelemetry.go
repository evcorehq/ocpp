// Package rpctelemetry records gRPC calls with OpenTelemetry: a span and a
// duration for each call ([ADR 0037]). The API server uses the server side, and
// the Decider client the client side.
//
// No span holds the text of an error, which can carry data of a driver. A span
// holds the request and the answer only when the operator asks for it, with the
// secrets masked ([ADR 0038]).
//
// [ADR 0037]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0037-opentelemetry.md
// [ADR 0038]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0038-payloads-in-traces.md
package rpctelemetry

import (
	"context"
	"path"
	"sync"
	"time"

	"github.com/evcorehq/ocpp/internal/mask"
	"github.com/evcorehq/ocppgateway/traceparent"
	"go.opentelemetry.io/otel/attribute"
	otelcodes "go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// Key is the name of the metadata and of the HTTP header with the trace of
// the caller (W3C Trace Context).
const Key = "traceparent"

// scope names this package as the source of its spans and metrics.
const scope = "github.com/evcorehq/ocpp/internal/rpctelemetry"

// The attributes of a call (OpenTelemetry semantic conventions for RPC).
const (
	systemKey attribute.Key = "rpc.system.name"
	methodKey attribute.Key = "rpc.method"
	statusKey attribute.Key = "rpc.response.status_code"

	requestKey attribute.Key = "ocpp.rpc.request"
	answerKey  attribute.Key = "ocpp.rpc.response"

	grpcSystem = "grpc"
)

// Recorder records the calls of one program. Use [New].
type Recorder struct {
	tracer trace.Tracer
	served metric.Float64Histogram
	called metric.Float64Histogram
	// payloads adds each request and answer to its span.
	payloads bool
}

// New returns a Recorder on the providers of the program. With payloads, each
// span holds the request and the answer, with their secrets masked.
func New(
	tracers trace.TracerProvider,
	meters metric.MeterProvider,
	payloads bool,
) *Recorder {
	meter := meters.Meter(scope)

	// Only a bad name or unit gives an error, and these are fixed.
	served, _ := meter.Float64Histogram(
		"rpc.server.call.duration",
		metric.WithUnit("s"),
		metric.WithDescription("Duration of a call to the APIs."),
		metric.WithExplicitBucketBoundaries(Buckets()...),
	)
	called, _ := meter.Float64Histogram(
		"rpc.client.call.duration",
		metric.WithUnit("s"),
		metric.WithDescription("Duration of a call to the Decider."),
		metric.WithExplicitBucketBoundaries(Buckets()...),
	)

	return &Recorder{
		tracer: tracers.Tracer(scope), served: served, called: called,
		payloads: payloads,
	}
}

// Buckets returns the bucket bounds, in seconds, that the semantic conventions
// advise for the duration of a request, and 30 seconds: a command waits that
// long for a station.
//
//nolint:revive // The numbers are the list of the conventions.
func Buckets() []float64 {
	return []float64{
		0.005, 0.01, 0.025, 0.05, 0.075, 0.1, 0.25, 0.5, 0.75, 1, 2.5, 5,
		7.5, 10, 30,
	}
}

// Trusted reports whether the caller behind ctx may set the trace. A caller
// without the API token gets a trace of its own, and its request does not show.
type Trusted func(ctx context.Context) bool

// UnaryServer records each call with one request and one answer. Health checks
// get no span: a probe asks every few seconds.
func (r *Recorder) UnaryServer(trusted Trusted) grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		request any,
		info *grpc.UnaryServerInfo,
		next grpc.UnaryHandler,
	) (any, error) {
		ctx, call := r.serve(ctx, info.FullMethod, trusted)

		if trusted(ctx) {
			r.payload(call, requestKey, request)
		}

		answer, err := next(ctx, request)
		if err == nil {
			r.payload(call, answerKey, answer)
		}

		call.end(err)

		return answer, err
	}
}

// StreamServer records each stream until its first message, or until it ends
// without one. An event stream stays open for weeks and polls the database, so
// the rest of it has no span.
func (r *Recorder) StreamServer(trusted Trusted) grpc.StreamServerInterceptor {
	return func(
		service any,
		stream grpc.ServerStream,
		info *grpc.StreamServerInfo,
		next grpc.StreamHandler,
	) error {
		_, call := r.serve(stream.Context(), info.FullMethod, trusted)

		err := next(service, &servedStream{ServerStream: stream, call: call})
		call.end(err)

		return err
	}
}

// UnaryClient records each call to another program and sends it the trace. It
// calls failed for each call that gives an error. It never gets the text of
// the error, which the other program wrote.
func (r *Recorder) UnaryClient(
	failed func(ctx context.Context, method string, code codes.Code),
) grpc.UnaryClientInterceptor {
	return func(
		ctx context.Context,
		method string,
		request, reply any,
		conn *grpc.ClientConn,
		invoke grpc.UnaryInvoker,
		options ...grpc.CallOption,
	) error {
		ctx, call := r.start(ctx, method, trace.SpanKindClient, r.called)

		value := traceparent.FromContext(ctx)
		if value != "" {
			ctx = metadata.AppendToOutgoingContext(ctx, Key, value)
		}

		r.payload(call, requestKey, request)

		err := invoke(ctx, method, request, reply, conn, options...)
		if err == nil {
			r.payload(call, answerKey, reply)
		}

		call.end(err)

		if err != nil {
			failed(ctx, path.Base(method), codeOf(err))
		}

		return err
	}
}

// payload adds message to the span of call under key, if the operator asked for
// it.
func (r *Recorder) payload(call *call, key attribute.Key, message any) {
	body, ok := message.(proto.Message)
	if !r.payloads || call.span == nil || !ok {
		return
	}

	// A message of the generated code always encodes.
	data, _ := protojson.Marshal(body)

	call.span.SetAttributes(key.String(mask.JSON(data)))
}

// serve starts the record of a call to this program.
func (r *Recorder) serve(
	ctx context.Context,
	method string,
	trusted Trusted,
) (context.Context, *call) {
	if method == healthpb.Health_Check_FullMethodName ||
		method == healthpb.Health_Watch_FullMethodName {
		return ctx, newCall(ctx, method, nil, r.served)
	}

	var caller string

	values := metadata.ValueFromIncomingContext(ctx, Key)
	if len(values) == oneValue && trusted(ctx) {
		caller = values[first]
	}

	return r.start(
		traceparent.NewContext(ctx, caller), method,
		trace.SpanKindServer, r.served,
	)
}

// A call names its trace once. More values are no W3C Trace Context.
const (
	oneValue = 1
	first    = 0
)

// start starts the span and the record of a call.
func (r *Recorder) start(
	ctx context.Context,
	method string,
	kind trace.SpanKind,
	duration metric.Float64Histogram,
) (context.Context, *call) {
	//nolint:spancheck // call.end ends the span.
	ctx, span := r.tracer.Start(ctx, method[skipSlash:],
		trace.WithSpanKind(kind),
		trace.WithAttributes(
			systemKey.String(grpcSystem), methodKey.String(method[skipSlash:]),
		),
	)

	//nolint:spancheck // call.end ends the span.
	return ctx, newCall(ctx, method, span, duration)
}

// skipSlash skips the slash that starts the full name of a gRPC method.
const skipSlash = 1

// call is the record of one call.
type call struct {
	at     time.Time
	span   trace.Span
	record func(seconds float64, attributes ...attribute.KeyValue)
	method string
	once   sync.Once
}

// newCall returns the record of a call that starts now. A nil span records
// the duration only.
func newCall(
	ctx context.Context,
	method string,
	span trace.Span,
	duration metric.Float64Histogram,
) *call {
	return &call{
		at:   time.Now(),
		span: span,
		record: func(seconds float64, attributes ...attribute.KeyValue) {
			duration.Record(ctx, seconds, metric.WithAttributes(attributes...))
		},
		method: method[skipSlash:],
		once:   sync.Once{},
	}
}

// end ends the record with the status of err, once.
func (c *call) end(err error) {
	c.once.Do(func() {
		code := statusKey.String(codeOf(err).String())

		c.record(time.Since(c.at).Seconds(),
			systemKey.String(grpcSystem), methodKey.String(c.method), code)

		if c.span == nil {
			return
		}

		c.span.SetAttributes(code)

		if err != nil {
			c.span.SetStatus(otelcodes.Error, codeOf(err).String())
		}

		c.span.End()
	})
}

// codeOf returns the gRPC status code of err. The end of a context is a status
// too: Canceled or DeadlineExceeded.
func codeOf(err error) codes.Code {
	code := status.Code(err)
	if code == codes.Unknown {
		return status.FromContextError(err).Code()
	}

	return code
}

// servedStream ends the record of its call with the first message.
type servedStream struct {
	grpc.ServerStream

	call *call
}

// SendMsg implements [grpc.ServerStream].
func (s *servedStream) SendMsg(message any) error {
	err := s.ServerStream.SendMsg(message)
	s.call.end(err)

	return err //nolint:wrapcheck // The stream needs the error as it is.
}
