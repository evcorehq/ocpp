//go:build !unit && !integration

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/evcorehq/ocpp/apiserver"
	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/ocpp/session"
	commandpb "github.com/evcorehq/ocppapi/command"
	"github.com/evcorehq/ocppcore/engine"
	"github.com/evcorehq/ocppcore/registry"
	"go.opentelemetry.io/otel/attribute"
	otelcodes "go.opentelemetry.io/otel/codes"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

const (
	// unknownCall has an Action that no version of OCPP defines.
	unknownCall = `[2,"odd-1","DriverSecret",{}]`
	// clearAccepted is the CALLRESULT of ClearCache, without its message id.
	clearAccepted = `[3,%q,{"status":"Accepted"}]`

	bootAnswer  = "answer BootNotification"
	otherAnswer = "answer other"
	clearCall   = "call ClearCache"
	pollEvery   = 10 * time.Millisecond

	// valueInError stands for a password in the text of an error.
	valueInError = "PASSWORD-7"
)

var (
	errValue = fmt.Errorf(
		"%w: rule broken by "+valueInError, engine.ErrInvalidCall,
	)
	errStoreFault = errors.New("store away")
)

// syncBuffer is a log that many goroutines write.
type syncBuffer struct {
	text bytes.Buffer
	mu   sync.Mutex
}

func (b *syncBuffer) Write(line []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.text.Write(line) //nolint:wrapcheck // A Buffer never fails.
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.text.String()
}

// recording keeps the telemetry of a core.
type recording struct {
	spans  *tracetest.SpanRecorder
	reader *sdkmetric.ManualReader
	logs   *syncBuffer
}

func newRecording() recording {
	return recording{
		spans:  tracetest.NewSpanRecorder(),
		reader: sdkmetric.NewManualReader(),
		logs:   &syncBuffer{text: bytes.Buffer{}, mu: sync.Mutex{}},
	}
}

func (r recording) providers() apiserver.Telemetry {
	return apiserver.Telemetry{
		Tracers: sdktrace.NewTracerProvider(
			sdktrace.WithSpanProcessor(r.spans),
		),
		Payloads: false,
		Meters:   sdkmetric.NewMeterProvider(sdkmetric.WithReader(r.reader)),
	}
}

func (r recording) logger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(r.logs, &slog.HandlerOptions{
		AddSource: false, Level: slog.LevelDebug, ReplaceAttr: nil,
	}))
}

// span waits for the span that match takes.
//
//nolint:ireturn // The SDK gives spans as an interface.
func (r recording) span(
	t *testing.T, name string, match func(sdktrace.ReadOnlySpan) bool,
) sdktrace.ReadOnlySpan {
	t.Helper()

	for end := time.Now().Add(waitTimeout); time.Now().Before(end); {
		ended := r.spans.Ended()

		index := slices.IndexFunc(ended, match)
		if index >= noMessage {
			return ended[index]
		}

		time.Sleep(pollEvery)
	}

	t.Fatalf("no span %q", name)

	return nil
}

// named waits for the span with the given name.
//
//nolint:ireturn // The SDK gives spans as an interface.
func (r recording) named(t *testing.T, name string) sdktrace.ReadOnlySpan {
	t.Helper()

	return r.span(t, name, func(span sdktrace.ReadOnlySpan) bool {
		return span.Name() == name
	})
}

// series returns the action, direction and outcome of each series of the
// message metric, for the version of subprotocol.
func (r recording) series(t *testing.T, subprotocol string) []string {
	t.Helper()

	var (
		all  metricdata.ResourceMetrics
		seen []string
	)

	err := r.reader.Collect(t.Context(), &all)
	if err != nil {
		t.Fatal(err)
	}

	for _, scoped := range all.ScopeMetrics {
		for _, kept := range scoped.Metrics {
			for _, set := range messageSets(kept) {
				seen = append(seen, seriesOf(t, set, subprotocol))
			}
		}
	}

	slices.Sort(seen)

	return seen
}

// messageSets returns the attributes of each series of the message metric, and
// none of another metric.
func messageSets(kept metricdata.Metrics) []attribute.Set {
	data, ok := kept.Data.(metricdata.Histogram[float64])
	if !ok || kept.Name != "ocpp.core.message.duration" {
		return nil
	}

	var sets []attribute.Set

	for _, point := range data.DataPoints {
		sets = append(sets, point.Attributes)
	}

	return sets
}

func seriesOf(t *testing.T, set attribute.Set, subprotocol string) string {
	t.Helper()

	if set.HasValue(stationAttr) {
		t.Error("the metric has the station id")
	}

	version, _ := set.Value(subprotocolAttr)
	if version.AsString() != subprotocol {
		t.Errorf("subprotocol = %s, want %s", version.AsString(), subprotocol)
	}

	action, _ := set.Value(actionAttr)
	direction, _ := set.Value(directionAttr)
	result, _ := set.Value(outcomeAttr)

	return strings.Join([]string{
		action.AsString(), direction.AsString(), result.AsString(),
	}, " ")
}

// recordedVersion is one OCPP version for the tests of the telemetry, and its
// BootNotification.
type recordedVersion struct{ version, boot string }

func recordedVersions() []recordedVersion {
	return []recordedVersion{
		{version: ocpp16, boot: bootCall},
		{version: ocpp201, boot: bootCall201},
		{version: ocpp21, boot: bootCall21},
	}
}

// clearCache sends a ClearCache, answers it as the station and returns the
// message id that the core gave it.
func (fix fixture) clearCache(t *testing.T) string {
	t.Helper()

	results := make(chan error, oneAnswer)

	go func() {
		_, err := fix.command.ClearCache(
			t.Context(), &commandpb.ClearCacheRequest{
				StationId: stationID, CustomData: nil,
			},
		)
		results <- err
	}()

	// Each version has the message id between the first two quotes that
	// follow the message type.
	_, rest, _ := strings.Cut(fix.sent(t), `[2,"`)
	messageID, _, _ := strings.Cut(rest, `"`)

	fix.frame(t, fmt.Sprintf(clearAccepted, messageID))

	err := <-results
	if err != nil {
		t.Fatalf("ClearCache: %v", err)
	}

	return messageID
}

// In each version, a CALL of the station and a command have a span with their
// action and message id, a count in the metric and a debug line. The answer of
// the station links to its command. The Action that a station made up is in no
// metric.
func TestCore_RecordsMessages(t *testing.T) {
	t.Parallel()

	for _, version := range recordedVersions() {
		t.Run(version.version, func(t *testing.T) {
			t.Parallel()

			record := newRecording()
			fix := newRecordedFixture(t, record.providers(), record.logger())
			fix.offered = []string{version.version}
			fix.version = version.version
			fix.connect(t)

			fix.frame(t, version.boot)
			fix.sent(t)

			id := fix.clearCache(t)

			fix.frame(t, unknownCall)
			fix.sent(t)

			checkMessages(t, record, id)

			want := []string{
				"BootNotification received answered",
				"ClearCache sent answered",
				"other received refused",
			}

			got := record.series(t, version.version)
			if !slices.Equal(got, want) {
				t.Errorf("series = %q, want %q", got, want)
			}
		})
	}
}

// checkMessages checks the spans and the log of TestCore_RecordsMessages.
func checkMessages(t *testing.T, record recording, commandID string) {
	t.Helper()

	boot := record.named(t, bootAnswer)
	if !slices.Contains(boot.Attributes(), messageAttr.String("boot-1")) {
		t.Errorf("attributes = %v, want boot-1", boot.Attributes())
	}

	refused := record.named(t, otherAnswer).Status().Code
	if refused != otelcodes.Error {
		t.Errorf("status of a refused CALL = %v, want Error", refused)
	}

	checkLink(t, record, commandID)

	logs := record.logs.String()
	for _, want := range []string{
		`"msg":"call refused"`, `"action":"DriverSecret"`,
		`"msg":"message handled"`, `"outcome":"answered"`,
		`"connection_id":"` + connID + `"`, `"message_id":"` + commandID,
	} {
		if !strings.Contains(logs, want) {
			t.Errorf("log has no %s: %s", want, logs)
		}
	}
}

// checkLink checks that the answer of the station links to its command.
func checkLink(t *testing.T, record recording, commandID string) {
	t.Helper()

	command := record.named(t, clearCall).SpanContext()
	answer := record.span(t, "answer to the command",
		func(span sdktrace.ReadOnlySpan) bool {
			return span.Name() == "handle frame" && slices.Contains(
				span.Attributes(), messageAttr.String(commandID),
			)
		})

	if !slices.ContainsFunc(answer.Links(), func(link sdktrace.Link) bool {
		return link.SpanContext.SpanID() == command.SpanID()
	}) {
		t.Errorf("links = %v, want the command", answer.Links())
	}
}

// A frame that is not OCPP-J marks its span.
func TestCore_RecordsMalformedFrame(t *testing.T) {
	t.Parallel()

	record := newRecording()
	fix := newRecordedFixture(t, record.providers(), record.logger())
	fix.connect(t)
	fix.frame(t, malformed)

	span := record.named(t, "handle frame")
	if got := span.Status().Description; got != "malformed frame dropped" {
		t.Errorf("status = %q, want the dropped frame", got)
	}
}

// Each way in which a command fails has its outcome. The log line has the text
// of a fault of the core only.
func TestMessages_CommandFails(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		err     error
		outcome outcome
		logged  string
	}{
		{session.ErrOffline, offline, "offline"},
		{registry.ErrUnknownStation, offline, "offline"},
		{session.ErrNoAnswer, noAnswer, "no_answer"},
		{session.ErrNotSent, notSent, "not_sent"},
		{errValue, notAllowed, string(notAllowed)},
		{engine.ErrNotAccepted, notAllowed, string(notAllowed)},
		{engine.ErrAlreadyAccepted, notAllowed, string(notAllowed)},
		{engine.ErrTooManyPasswords, notAllowed, string(notAllowed)},
		{context.Canceled, canceled, "canceled"},
		{context.DeadlineExceeded, canceled, "canceled"},
		{errStoreFault, failed, "store away"},
	} {
		t.Run(test.err.Error(), func(t *testing.T) {
			t.Parallel()

			checkFailure(t, test.err, test.outcome, test.logged)
		})
	}
}

func checkFailure(
	t *testing.T, err error, want outcome, logged string,
) {
	t.Helper()

	record := newRecording()
	newMessages(
		record.providers(), operator.DefaultSlug, record.logger(),
	).send(t.Context(), message{
		stationID: stationID, subprotocol: ocpp16, action: "Reset",
		messageID: "r1", known: true, payload: nil,
	}, func(context.Context) reply {
		return reply{err: err, code: "", description: "", payload: nil}
	})

	got := record.series(t, ocpp16)
	if !slices.Equal(got, []string{"Reset sent " + string(want)}) {
		t.Errorf("series = %q, want %q", got, want)
	}

	logs := record.logs.String()
	if !strings.Contains(logs, `"msg":"command not answered"`) ||
		!strings.Contains(logs, fmt.Sprintf(`"error":%q`, logged)) ||
		strings.Contains(logs, valueInError) {
		t.Errorf("log = %s, want the error %s", logs, logged)
	}
}

// The span of a command holds its payload and its answer only when the operator
// asks for it, and never the password.
func TestMessages_Payloads(t *testing.T) {
	t.Parallel()

	for _, payloads := range []bool{true, false} {
		record := newRecording()
		providers := record.providers()
		providers.Payloads = payloads

		newMessages(
			providers, operator.DefaultSlug, record.logger(),
		).send(t.Context(), message{
			stationID: stationID, subprotocol: ocpp16,
			action: "ChangeConfiguration", messageID: "c1", known: true,
			payload: []byte(`{"key":"AuthorizationKey","value":"` +
				valueInError + `"}`),
		}, func(context.Context) reply {
			return reply{
				err: nil, code: "", description: "",
				payload: []byte(resetAccepted),
			}
		})

		got := record.named(t, "call ChangeConfiguration").Attributes()
		for _, want := range []attribute.KeyValue{
			requestAttr.String(`{"key":"AuthorizationKey","value":"***"}`),
			responseAttr.String(resetAccepted),
		} {
			if slices.Contains(got, want) != payloads {
				t.Errorf("payloads %v: attributes = %v", payloads, got)
			}
		}
	}
}

// "The Charging Station or CSMS SHALL NOT show the IdToken in any logging"
// (C04.FR.04). The core refuses a signed message that breaks a rule, and its
// span shows the message as it came.
func TestMessages_signedPIN(t *testing.T) {
	t.Parallel()

	const (
		pin = "482913"
		// authorize has the payload {"idToken":{"idToken":"482913",
		// "type":"KeyCode"}} and a signatures member, which the spec forbids.
		encoded = "eyJpZFRva2VuIjp7ImlkVG9rZW4iOiI0ODI5MTMiLCJ0eXBlIjoi" +
			"S2V5Q29kZSJ9fQ"
		authorize = `[2,"auth-1","Authorize-Signed",{"payload":"` + encoded +
			`","protected":"e30","signature":"abc","signatures":[]}]`
	)

	for _, version := range []string{engine.OCPP201, ocpp21} {
		record := newRecording()
		providers := record.providers()
		providers.Payloads = true

		newBench(t, version, providers, record.logger(), keepStores).
			open(t).frame(t, authorize, time.Now())

		shown := spanTexts(record)
		if !strings.Contains(shown, `"payload":{"idToken"`) ||
			strings.Contains(shown, encoded) || strings.Contains(shown, pin) {
			t.Errorf("%s: the spans show %s", version, shown)
		}
	}
}

// spanTexts returns the values of all attributes of the spans of record.
func spanTexts(record recording) string {
	var texts strings.Builder

	for _, span := range record.spans.Ended() {
		for _, each := range span.Attributes() {
			texts.WriteString(each.Value.String())
		}
	}

	return texts.String()
}
