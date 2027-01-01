package main

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/evcorehq/ocpp/apiserver"
	"github.com/evcorehq/ocpp/internal/mask"
	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/ocpp/postgres"
	"github.com/evcorehq/ocpp/session"
	"github.com/evcorehq/ocppcore"
	"github.com/evcorehq/ocppcore/engine"
	"github.com/evcorehq/ocppcore/registry"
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
	// offline is a command that was not sent: the station has no connection.
	offline outcome = "offline"
	// notSent is a command that was not sent: an earlier one still waited for
	// its answer when the time ran out.
	notSent outcome = "not_sent"
	// noAnswer is a command that may have been sent and got no answer: the time
	// ran out, or the connection closed after the CALL went out.
	noAnswer outcome = "no_answer"
	// notAllowed is a command that OCPP does not let the core send: a value
	// that breaks a rule, a registration status that does not allow it, or a
	// password that could lock the station out.
	notAllowed outcome = "not_allowed"
	// canceled is a command whose caller stopped waiting.
	canceled outcome = "canceled"
	// failed is a CALL that met a fault of the core.
	failed outcome = "failed"
)

// outcomeOf returns the outcome of a command that failed with err.
func outcomeOf(err error) outcome {
	switch {
	case errors.Is(err, session.ErrOffline),
		errors.Is(err, registry.ErrUnknownStation):
		return offline
	case errors.Is(err, engine.ErrInvalidCall),
		errors.Is(err, engine.ErrNotAccepted),
		errors.Is(err, engine.ErrAlreadyAccepted),
		errors.Is(err, engine.ErrTooManyPasswords):
		return notAllowed
	case errors.Is(err, session.ErrNotSent):
		return notSent
	case errors.Is(err, session.ErrNoAnswer):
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
	// subprotocol gives the OCPP version.
	subprotocol string
	action      string
	messageID   string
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

// messages records each OCPP message of one operator: the CALLs of the
// stations, the commands of the CSMS and their answers.
type messages struct {
	// slug names the operator of the stations.
	slug     operator.Slug
	tracer   trace.Tracer
	duration metric.Float64Histogram
	logger   *slog.Logger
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

// newMessages returns the messages of the operator with the slug.
func newMessages(
	record apiserver.Telemetry,
	slug operator.Slug,
	logger *slog.Logger,
) *messages {
	// Only a bad name or unit gives an error, and these are fixed.
	duration, _ := record.Meters.Meter(scope).Float64Histogram(
		"ocpp.core.message.duration",
		metric.WithUnit("s"),
		metric.WithDescription("Time to handle a CALL or SEND of a station, "+
			"or to get the answer of a station to a command."),
		metric.WithExplicitBucketBoundaries(messageBuckets()...),
	)

	return &messages{
		tracer:   record.Tracers.Tracer(scope),
		duration: duration,
		logger:   logger.With(slog.String(operatorKey, string(slug))),
		slug:     slug,
		waiting:  sync.Map{},
		payloads: record.Payloads,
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

// received is the [session.ReceiveFunc] that records each message of a
// station.
func (m *messages) received(
	ctx context.Context,
	conn session.Connection,
	got engine.Message,
	handle func(context.Context) (engine.Step, error),
) (engine.Step, error) {
	var (
		step engine.Step
		err  error
	)

	ctx = postgres.WithMessage(ctx, conn.ConnectionID, got.ID)

	//nolint:exhaustive // Each other kind answers a CALL of the CSMS.
	switch got.Kind {
	case engine.KindCall:
		m.receive(ctx, messageOf(conn.StationID, conn.Subprotocol, got),
			func(ctx context.Context) reply {
				step, err = handle(ctx)

				return replyOf(step.Answer, errors.Join(err, step.Fault))
			},
		)
	case engine.KindSend:
		m.take(ctx, messageOf(conn.StationID, conn.Subprotocol, got),
			func(ctx context.Context) error {
				step, err = handle(ctx)

				return errors.Join(err, step.Fault)
			},
		)
	default:
		step, err = handle(ctx)
		if !step.Answered.IsZero() {
			m.answer(ctx, conn.StationID, step.Answered)
		}
	}

	return step, err
}

// sent sends command with call, and records it until its answer.
func (m *messages) sent(
	ctx context.Context,
	command session.Command,
	call func(context.Context, session.Command) (engine.Message, error),
) (engine.Message, error) {
	var (
		answer engine.Message
		err    error
	)

	m.send(ctx, messageOf(
		command.StationID, command.Subprotocol, command.Call,
	),
		func(ctx context.Context) reply {
			answer, err = call(ctx, command)

			return replyOf(answer, err)
		},
	)

	return answer, err
}

// messageOf names a CALL or SEND of the station or for it.
func messageOf(
	stationID, subprotocol string,
	named engine.Message,
) message {
	return message{
		stationID:   stationID,
		subprotocol: subprotocol,
		action:      named.Action,
		messageID:   named.ID,
		known:       named.Known,
		payload:     named.Payload,
	}
}

// replyOf returns what answer and err say about a CALL.
func replyOf(answer engine.Message, err error) reply {
	return reply{
		err: err, code: answer.ErrorCode,
		description: answer.ErrorDescription, payload: answer.Payload,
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

// take records a SEND message of a station that work takes. It gets no answer,
// so take logs one that breaks the spec.
func (m *messages) take(
	ctx context.Context,
	call message,
	work func(context.Context) error,
) {
	start := time.Now()

	ctx, span := m.tracer.Start(ctx, "take SEND",
		trace.WithSpanKind(trace.SpanKindInternal), m.attributesOf(call),
	)
	defer span.End()

	m.payload(span, requestAttr, call.payload)

	err := work(ctx)
	result := taken

	switch {
	case errors.Is(err, engine.ErrDropped):
		result = dropped

		m.logger.With(connAttrs(ctx)...).WarnContext(ctx,
			"SEND message dropped",
			slog.String(stationKey, call.stationID),
			slog.String(actionKey, call.action),
			slog.String(messageKey, call.messageID),
			slog.Any(errorKey, err),
		)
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

	key := keyOf(call.stationID, call.messageID)

	m.waiting.Store(key, span.SpanContext())
	defer m.waiting.Delete(key)

	m.payload(span, requestAttr, call.payload)

	got := work(ctx)
	result := answered

	m.payload(span, responseAttr, got.payload)

	switch {
	case got.err != nil:
		result = outcomeOf(got.err)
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
func (m *messages) answer(
	ctx context.Context,
	stationID string,
	call ocppcore.PendingCall,
) {
	span := trace.SpanFromContext(ctx)
	span.SetAttributes(
		actionAttr.String(call.Action), messageAttr.String(call.MessageId),
	)

	waiting, _ := m.waiting.Load(keyOf(stationID, call.MessageId))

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
		subprotocolAttr.String(done.subprotocol),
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
func keyOf(stationID, messageID string) commandKey {
	return commandKey{
		stationID: strings.ToLower(stationID),
		messageID: messageID,
	}
}
