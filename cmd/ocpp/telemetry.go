package main

import (
	"context"
	"io"
	"log/slog"
	"os"
	"runtime/debug"

	"github.com/evcorehq/ocpp/apiserver"
	"github.com/evcorehq/ocpp/internal/rpctelemetry"
	"github.com/evcorehq/ocpp/link"
	"github.com/evcorehq/ocpp/settings"
	"github.com/evcorehq/ocppgateway/telemetry"
	otelcodes "go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// serviceName names the program in its telemetry.
const serviceName = "ocpp"

// scope names this program as the source of its spans.
const scope = "github.com/evcorehq/ocpp/cmd/ocpp"

// The log keys that every line about a station message shares (docs/adr/0037).
const (
	operatorKey   = "operator"
	stationKey    = "station_id"
	connectionKey = "connection_id"
	gatewayKey    = "gateway_id"
	actionKey     = "action"
	messageKey    = "message_id"
)

// startTelemetry sets up the logs, traces and metrics of the core.
func startTelemetry(
	ctx context.Context,
	config settings.Core,
	output io.Writer,
) (*telemetry.Telemetry, error) {
	// Without a host name the telemetry names no instance.
	instance, _ := os.Hostname()

	//nolint:wrapcheck // the error names the telemetry.
	return telemetry.Start(ctx, telemetry.Config{
		Endpoint:  config.TelemetryEndpoint,
		LogOutput: output,
		Service:   serviceName,
		Version:   version(),
		Instance:  instance,
		LogLevel:  config.LogLevel,
	})
}

// version returns the version of the module the program was built from.
func version() string {
	info, _ := debug.ReadBuildInfo()

	return info.Main.Version
}

// stopTelemetry sends the last telemetry, for at most 1.5 seconds.
func stopTelemetry(ctx context.Context, record *telemetry.Telemetry) {
	err := record.Shutdown(ctx)
	if err != nil {
		record.Logger().WarnContext(ctx, "stop the telemetry",
			slog.Any(errorKey, err))
	}
}

// providers returns the providers of record, for the settings of config.
func providers(
	record *telemetry.Telemetry,
	config settings.Core,
) apiserver.Telemetry {
	return apiserver.Telemetry{
		Tracers: record.TracerProvider(), Meters: record.MeterProvider(),
		Payloads: config.TelemetryPayloads,
	}
}

// background runs work that no message or request started, in a trace of its
// own called name.
func background(
	ctx context.Context,
	tracers trace.TracerProvider,
	name string,
	work func(context.Context) error,
) error {
	ctx, span := tracers.Tracer(scope).Start(ctx, name, trace.WithNewRoot())
	defer span.End()

	err := work(ctx)
	if err != nil {
		span.SetStatus(otelcodes.Error, name+" failed")
	}

	return err
}

// decidersRecorded returns the option that records the calls to the Decider.
// Some messages have a fallback, which hides the fault from the station and
// from the caller (ADR 0017): the log line is the only sign of it.
//
//nolint:ireturn // gRPC has options as an interface.
func decidersRecorded(
	record apiserver.Telemetry,
	logger *slog.Logger,
) grpc.DialOption {
	calls := rpctelemetry.New(record.Tracers, record.Meters, record.Payloads)

	return grpc.WithChainUnaryInterceptor(withoutText, calls.UnaryClient(func(
		ctx context.Context, method string, code codes.Code,
	) {
		logger.With(connAttrs(ctx)...).WarnContext(
			ctx, "decider gave no answer",
			slog.String(actionKey, method),
			slog.String(errorKey, code.String()),
		)
	}))
}

// withoutText takes the text out of the error of a call to the Decider. The
// CSMS writes that text, so it can hold an idToken, and the error goes to the
// log. The code stays.
func withoutText(
	ctx context.Context,
	method string,
	request, reply any,
	conn *grpc.ClientConn,
	call grpc.UnaryInvoker,
	options ...grpc.CallOption,
) error {
	err := call(ctx, method, request, reply, conn, options...)
	if err == nil {
		return nil
	}

	//nolint:wrapcheck // the status is the error of the call
	return status.Error(status.Code(err), "the text of the CSMS is left out")
}

// connKey is the context key of the connection whose message is handled.
type connKey struct{}

// connAttrs names the connection behind ctx on a log line.
func connAttrs(ctx context.Context) []any {
	conn, ok := ctx.Value(connKey{}).(link.Conn)
	if !ok {
		return nil
	}

	return []any{
		slog.String(connectionKey, conn.ConnectionID),
		slog.String(gatewayKey, conn.GatewayID),
	}
}

// namedEngine is an engine that gives its connection to the log lines: the
// ports of a version engine know the station only.
type namedEngine struct {
	link.Engine
}

// Open implements [link.Engine].
func (e namedEngine) Open(ctx context.Context, conn link.Conn) error {
	//nolint:wrapcheck // the engine names its faults.
	return e.Engine.Open(context.WithValue(ctx, connKey{}, conn), conn)
}

// Frame implements [link.Engine].
func (e namedEngine) Frame(
	ctx context.Context,
	conn link.Conn,
	frame link.Frame,
) error {
	//nolint:wrapcheck // the engine names its faults.
	return e.Engine.Frame(context.WithValue(ctx, connKey{}, conn), conn, frame)
}

// Closed implements [link.Engine].
func (e namedEngine) Closed(
	ctx context.Context,
	conn link.Conn,
	closure link.Closure,
) error {
	//nolint:wrapcheck // the engine names its faults.
	return e.Engine.Closed(
		context.WithValue(ctx, connKey{}, conn), conn, closure,
	)
}

// warnFrame logs a frame of the station on conn that the core does not take,
// and marks its span.
func warnFrame(
	ctx context.Context,
	logger *slog.Logger,
	conn link.Conn,
	text string,
	err error,
) {
	trace.SpanFromContext(ctx).SetStatus(otelcodes.Error, text)
	logger.With(connAttrs(ctx)...).WarnContext(ctx, text,
		slog.String(stationKey, conn.StationID), slog.Any(errorKey, err),
	)
}
