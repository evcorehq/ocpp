package main

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/evcorehq/ocpp/internal/mask"
	"github.com/evcorehq/ocpp/operator"
	"go.opentelemetry.io/otel/attribute"
	otelcodes "go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
)

// The attributes of the spans and metrics of a message (docs/adr/0037).
const (
	operatorAttr    attribute.Key = "ocpp.operator"
	stationAttr     attribute.Key = "ocpp.station_id"
	messageAttr     attribute.Key = "ocpp.message_id"
	errorCodeAttr   attribute.Key = "ocpp.error_code"
	actionAttr      attribute.Key = "ocpp.action"
	subprotocolAttr attribute.Key = "ocpp.subprotocol"
	directionAttr   attribute.Key = "ocpp.direction"
	outcomeAttr     attribute.Key = "ocpp.outcome"
	requestAttr     attribute.Key = "ocpp.request"
	responseAttr    attribute.Key = "ocpp.response"
)

// The directions of a CALL, seen from the core.
const (
	received = "received"
	sent     = "sent"
)

// otherAction is the action of a CALL that OCPP does not define. The station
// chose its text, so a metric never has it.
const otherAction = "other"

// outcome is how a CALL ended.
type outcome string

const (
	// answered is a CALL with a CALLRESULT.
	answered outcome = "answered"
	// refused is a CALL with a CALLERROR.
	refused outcome = "refused"
	// taken is a SEND message, which gets no answer.
	taken outcome = "taken"
	// dropped is a SEND message that breaks the spec.
	dropped outcome = "dropped"
	// offline is a command whose station has no connection, or closed it.
	offline outcome = "offline"
	// noAnswer is a command that the station did not answer in time.
	noAnswer outcome = "no_answer"
	// notAllowed is a command that OCPP does not let the core send: a value
	// that breaks a rule, or a station that is not accepted.
	notAllowed outcome = "not_allowed"
	// canceled is a command whose caller stopped waiting.
	canceled outcome = "canceled"
	// failed is a CALL that met a fault of the core.
	failed outcome = "failed"
)

// commandErrors are the errors with which a version engine reports a command
// that the station did not answer. A nil error is one that the version does
// not have.
type commandErrors struct {
	offline, noAnswer, invalid, notAccepted error
}

// outcome returns the outcome that err stands for.
func (e commandErrors) outcome(err error) outcome {
	switch {
	case errors.Is(err, e.offline):
		return offline
	case errors.Is(err, e.invalid), errors.Is(err, e.notAccepted):
		return notAllowed
	case errors.Is(err, e.noAnswer):
		return noAnswer
	case errors.Is(err, context.Canceled),
		errors.Is(err, context.DeadlineExceeded):
		return canceled
	default:
		return failed
	}
}

// message names one CALL, in either direction.
type message struct {
	stationID string
	action    string
	messageID string
	// known reports whether the OCPP version defines the action.
	known bool
	// payload is the payload of the CALL, as it is on the wire.
	payload []byte
}

// reply is what a CALL got: the code and description of a CALLERROR, or the
// error that left it without an answer. The zero reply is a CALLRESULT.
type reply struct {
	err         error
	code        string
	description string
	// payload is the payload of the CALLRESULT, or the details of the
	// CALLERROR.
	payload []byte
}

// messages records each OCPP message of one version: the CALLs of the
// stations, the commands of the CSMS and their answers.
type messages struct {
	// slug names the operator of the stations.
	slug        operator.Slug
	tracer      trace.Tracer
	duration    metric.Float64Histogram
	logger      *slog.Logger
	subprotocol string
	failures    commandErrors
	// waiting has the span context of each command without an answer, by
	// commandKey.
	waiting sync.Map
	// payloads adds the payloads to the spans (docs/adr/0038).
	payloads bool
}

// commandKey names a command that waits for its answer.
type commandKey struct {
	stationID, messageID string
}

// newMessages returns the messages of one operator and of the version of
// subprotocol, whose commands fail with failures.
func newMessages(
	needed ports,
	subprotocol string,
	failures commandErrors,
) *messages {
	// Only a bad name or unit gives an error, and these are fixed.
	duration, _ := needed.Record.Meters.Meter(scope).Float64Histogram(
		"ocpp.core.message.duration",
		metric.WithUnit("s"),
		metric.WithDescription("Time to handle a CALL or SEND of a station, "+
			"or to get the answer of a station to a command."),
		metric.WithExplicitBucketBoundaries(messageBuckets()...),
	)

	return &messages{
		tracer:      needed.Record.Tracers.Tracer(scope),
		duration:    duration,
		logger:      needed.Logger,
		slug:        needed.Slug,
		subprotocol: subprotocol,
		failures:    failures,
		waiting:     sync.Map{},
		payloads:    needed.Record.Payloads,
	}
}

// messageBuckets returns the bucket bounds, in seconds, of a message: from
// 1 ms to the 30 seconds after which a CALL has no answer.
//
//nolint:revive // The numbers are the bounds.
func messageBuckets() []float64 {
	return []float64{
		0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30,
	}
}

// receive records a CALL of a station that work answers.
func (m *messages) receive(
	ctx context.Context,
	call message,
	work func(context.Context) reply,
) {
	start := time.Now()

	ctx, span := m.tracer.Start(ctx, "answer CALL",
		trace.WithSpanKind(trace.SpanKindInternal), m.attributesOf(call),
	)
	defer span.End()

	m.payload(span, requestAttr, call.payload)

	got := work(ctx)
	result := answered

	m.payload(span, responseAttr, got.payload)

	switch {
	case got.err != nil:
		// The caller logs the error, with the trace of the frame.
		result = failed
	case got.code != "":
		result = refused

		refusal{
			message: call, code: got.code, description: got.description,
		}.log(ctx, m.logger)
	default:
	}

	if !call.known {
		call.action = otherAction
	}

	span.SetName("answer " + call.action)
	m.end(ctx, ending{
		message: call, direction: received, code: got.code, result: result,
		took: time.Since(start),
	})
}

// take records a SEND message of a station, which gets no answer. work reports
// whether its error is a breach of the spec: take logs that one and drops the
// message, and returns any other error.
func (m *messages) take(
	ctx context.Context,
	call message,
	work func(context.Context) (bool, error),
) error {
	start := time.Now()

	ctx, span := m.tracer.Start(ctx, "take SEND",
		trace.WithSpanKind(trace.SpanKindInternal), m.attributesOf(call),
	)
	defer span.End()

	m.payload(span, requestAttr, call.payload)

	breach, err := work(ctx)
	result := taken

	switch {
	case breach:
		result = dropped

		m.logger.With(connAttrs(ctx)...).WarnContext(ctx,
			"SEND message dropped",
			slog.String(stationKey, call.stationID),
			slog.String(actionKey, call.action),
			slog.String(messageKey, call.messageID),
			slog.Any(errorKey, err),
		)

		err = nil
	case err != nil:
		result = failed
	default:
	}

	if !call.known {
		call.action = otherAction
	}

	span.SetName("take " + call.action)
	m.end(ctx, ending{
		message: call, direction: received, code: "", result: result,
		took: time.Since(start),
	})

	return err
}

// send records a command that work sends to a station, until its answer.
func (m *messages) send(
	ctx context.Context,
	call message,
	work func(context.Context) reply,
) {
	start := time.Now()

	ctx, span := m.tracer.Start(ctx, "call "+call.action,
		trace.WithSpanKind(trace.SpanKindClient), m.attributesOf(call),
	)
	defer span.End()

	key := keyOf(call)

	m.waiting.Store(key, span.SpanContext())
	defer m.waiting.Delete(key)

	m.payload(span, requestAttr, call.payload)

	got := work(ctx)
	result := answered

	m.payload(span, responseAttr, got.payload)

	switch {
	case got.err != nil:
		result = m.failures.outcome(got.err)
		m.warn(ctx, call, result, got.err)
	case got.code != "":
		result = refused
	default:
	}

	m.end(ctx, ending{
		message: call, direction: sent, code: got.code, result: result,
		took: time.Since(start),
	})
}

// payload adds data to span under key, if there is any and the operator asked
// for it.
func (m *messages) payload(
	span trace.Span, key attribute.Key, data []byte,
) {
	if m.payloads && len(data) > noBytes {
		span.SetAttributes(key.String(mask.JSON(data)))
	}
}

// noBytes is the length of a payload that is not there.
const noBytes = 0

// warn logs a command that got no answer. It has the text of a fault of the
// core only: the one of a value that breaks a rule can have the value.
func (m *messages) warn(
	ctx context.Context,
	call message,
	result outcome,
	err error,
) {
	reason := slog.String(errorKey, string(result))
	if result == failed {
		reason = slog.Any(errorKey, err)
	}

	m.logger.WarnContext(ctx, "command not answered",
		slog.String(stationKey, call.stationID),
		slog.String(actionKey, call.action),
		slog.String(messageKey, call.messageID),
		reason,
	)
}

// answer links the span of the frame in ctx, which answers a command, to the
// span of that command. OCPP carries no trace, so they are two traces. It
// finds a command of this instance only (docs/adr/0037).
func (m *messages) answer(ctx context.Context, call message) {
	span := trace.SpanFromContext(ctx)
	span.SetAttributes(
		actionAttr.String(call.action), messageAttr.String(call.messageID),
	)

	waiting, _ := m.waiting.Load(keyOf(call))

	command, ok := waiting.(trace.SpanContext)
	if ok {
		span.AddLink(trace.Link{SpanContext: command, Attributes: nil})
	}
}

// ending is a CALL or SEND that ended.
type ending struct {
	message

	direction string
	code      string
	result    outcome
	took      time.Duration
}

// end records how a CALL ended, on its span in ctx, in the metric and in the
// log.
func (m *messages) end(ctx context.Context, done ending) {
	span := trace.SpanFromContext(ctx)
	span.SetAttributes(outcomeAttr.String(string(done.result)))

	if done.code != "" {
		span.SetAttributes(errorCodeAttr.String(done.code))
	}

	if done.result != answered && done.result != taken {
		span.SetStatus(otelcodes.Error, string(done.result))
	}

	m.duration.Record(ctx, done.took.Seconds(), metric.WithAttributes(
		subprotocolAttr.String(m.subprotocol),
		actionAttr.String(done.action),
		directionAttr.String(done.direction),
		outcomeAttr.String(string(done.result)),
	))

	m.logger.With(connAttrs(ctx)...).DebugContext(ctx, "message handled",
		slog.String(stationKey, done.stationID),
		slog.String(actionKey, done.action),
		slog.String(messageKey, done.messageID),
		slog.String("direction", done.direction),
		slog.String("outcome", string(done.result)),
		slog.Float64("duration_ms",
			float64(done.took)/float64(time.Millisecond)),
	)
}

// attributesOf names call on its span.
//
//nolint:ireturn // OpenTelemetry has options as an interface.
func (m *messages) attributesOf(call message) trace.SpanStartEventOption {
	return trace.WithAttributes(
		operatorAttr.String(string(m.slug)),
		stationAttr.String(call.stationID),
		actionAttr.String(call.action),
		messageAttr.String(call.messageID),
	)
}

// keyOf returns the key of a command. The core compares station identities
// without regard to case.
func keyOf(call message) commandKey {
	return commandKey{
		stationID: strings.ToLower(call.stationID),
		messageID: call.messageID,
	}
}
