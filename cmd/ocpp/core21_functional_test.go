//go:build !unit && !integration

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/evcorehq/ocpp/grpc21/command"
	"github.com/evcorehq/ocpp/session21"
	"github.com/evcorehq/ocpp21/chargingstation"
	domain "github.com/evcorehq/ocpp21/events"
	"github.com/evcorehq/ocpp21/memstore"
	"github.com/evcorehq/ocpp21/store"
	"github.com/evcorehq/ocpp21j"
	commandpb "github.com/evcorehq/ocppapi/ocpp21/command"
	datapb "github.com/evcorehq/ocppapi/ocpp21/data"
	eventspb "github.com/evcorehq/ocppapi/ocpp21/events"
	"github.com/evcorehq/ocppapi/ocpp21/types"
	"github.com/evcorehq/ocppcore"
	otelcodes "go.opentelemetry.io/otel/codes"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const ocpp21 = "ocpp2.1"

var errStoreClosed = errors.New("store closed")

// Frames of the Charging Station, in the layout of OCPP-J 2.1 section 4.2,
// with the payloads of OCPP 2.1 part 2, section 1.
const (
	bootCall21 = `[2,"boot-1","BootNotification",{"reason":"PowerUp",` +
		`"chargingStation":{"model":"SingleSocket","vendorName":"VendorX"}}]`
	heartbeatCall21   = `[2,"hb-1","Heartbeat",{}]`
	nextHeartbeat21   = `[2,"hb-2","Heartbeat",{}]`
	noFields21        = `{}`
	notBootAnswered21 = "sent %s, want the BootNotification answer"
	streamData21      = `{"id":1,"pending":0,"basetime":` +
		`"2026-12-25T10:00:00Z","data":[{"t":0,"v":"230.1"}]}`
)

// memoryStore21 keeps the OCPP 2.1 state and events in memory.
type memoryStore21 struct {
	*memstore.Store
}

func (memoryStore21) SaveConnectionEvent(
	context.Context, string, domain.Record,
) error {
	return nil
}

// After gives no event: the tests of package postgres cover the log.
func (memoryStore21) After(
	context.Context, string, int,
) ([]*eventspb.Event, error) {
	return nil, nil
}

func memoryStores21() stores21 {
	kept := memoryStore21{Store: memstore.New()}

	return stores21{Store: kept, Events: kept}
}

// newFixture21 plays a station that offers both versions, OCPP 2.1 first.
func newFixture21(t *testing.T) fixture {
	t.Helper()

	fix := newFixture(t)
	fix.offered = []string{ocpp21, ocpp16}
	fix.version = ocpp21

	return fix
}

// Without a CSMS the core answers Pending to a BootNotification (ADR 0017),
// and the Data API gives what the station reported (B01).
func TestCore21_AnswersBootNotification(t *testing.T) {
	t.Parallel()

	fix := newFixture21(t)
	fix.connect(t)
	fix.frame(t, bootCall21)

	got := fix.sent(t)
	if !strings.HasPrefix(got, bootAnswered) ||
		!strings.Contains(got, `"status":"Pending"`) {
		t.Errorf("sent %s, want Pending for boot-1", got)
	}

	answer, err := datapb.NewDataServiceClient(fix.conn).GetChargingStation(
		t.Context(), &datapb.GetChargingStationRequest{StationId: stationID},
	)
	if err != nil {
		t.Fatalf("GetChargingStation: %v", err)
	}

	const want = "VendorX"

	boot := answer.GetChargingStation().GetBootNotification()
	if got := boot.GetChargingStation().GetVendorName(); got != want {
		t.Errorf("vendorName = %q, want %q", got, want)
	}
}

// A station that waits for its acceptance may send only what the CSMS asks
// for: a TriggerMessage opens the way for that message (B02.FR.02 and
// F06).
func TestCore21_TriggerOpensPendingStation(t *testing.T) {
	t.Parallel()

	fix := newFixture21(t)
	fix.connect(t)
	fix.frame(t, bootCall21)
	fix.sent(t)
	fix.frame(t, heartbeatCall21)

	if got := fix.sent(t); !strings.Contains(got, `"SecurityError"`) {
		t.Errorf("sent %s, want SecurityError while Pending", got)
	}

	answers := make(chan error, oneAnswer)

	go func() {
		_, err := commandpb.NewCommandServiceClient(fix.conn).TriggerMessage(
			context.Background(), &commandpb.TriggerMessageRequest{
				StationId: stationID,
				RequestedMessage: types.
					MessageTriggerEnumType_MESSAGE_TRIGGER_ENUM_TYPE_HEARTBEAT,
				CustomTrigger: nil,
				Evse:          nil,
				CustomData:    nil,
			},
		)
		answers <- err
	}()

	fix.accept21(t, triggerRequest)

	err := <-answers
	if err != nil {
		t.Fatalf("TriggerMessage: %v", err)
	}

	fix.frame(t, nextHeartbeat21)

	if got := fix.sent(t); !strings.HasPrefix(got, `[3,"hb-2",{`) {
		t.Errorf("sent %s, want the answer of the Heartbeat", got)
	}
}

// A CSMS SHALL accept a station before it starts a transaction (B02.FR.05).
func TestCore21_NoTransactionWhilePending(t *testing.T) {
	t.Parallel()

	const remoteStart = 7

	fix := newFixture21(t)
	fix.connect(t)
	fix.frame(t, bootCall21)
	fix.sent(t)

	request := new(commandpb.RequestStartTransactionRequest)
	request.StationId = stationID
	request.RemoteStartId = remoteStart
	request.IdToken = &types.IdTokenType{ //nolint:exhaustruct_v5 // optional
		IdToken: "04A1B2C3",
		Type:    "ISO14443",
	}

	_, err := commandpb.NewCommandServiceClient(fix.conn).
		RequestStartTransaction(t.Context(), request)
	if status.Code(err) != codes.FailedPrecondition {
		t.Errorf("RequestStartTransaction: %v, want FailedPrecondition", err)
	}
}

// An identity has no space (Part 4, section 3.1.1).
func TestEngine21_Allows(t *testing.T) {
	t.Parallel()

	var engine engine21

	if engine.Allows("CS 001") || !engine.Allows(stationID) {
		t.Error("OCPP 2.1 allows a wrong identity, or not a right one")
	}
}

// accept21 answers Accepted to the next CALL of the core, which must be action.
func (fix fixture) accept21(t *testing.T, action ocpp21j.Action) {
	t.Helper()
	fix.answer21(t, action, `{"status":"Accepted"}`)
}

// answer21 answers payload to the next CALL of the core, which must be action.
func (fix fixture) answer21(
	t *testing.T,
	action ocpp21j.Action,
	payload string,
) {
	t.Helper()

	parsed, err := ocpp21j.Parse([]byte(fix.sent(t)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	call, ok := parsed.(ocpp21j.Call)
	if !ok || call.Action() != action {
		t.Fatalf("sent %v, want a CALL of %s", parsed, action)
	}

	reply, err := ocpp21j.NewCallResult(
		call.MessageId(), json.RawMessage(payload),
	)
	if err != nil {
		t.Fatalf("NewCallResult: %v", err)
	}

	data, err := reply.MarshalJSON()
	if err != nil {
		t.Fatalf("MarshalJSON: %v", err)
	}

	fix.frame(t, string(data))
}

// A frame that is not OCPP-J is dropped; the next CALL still gets its
// answer.
func TestCore21_DropsMalformedFrame(t *testing.T) {
	t.Parallel()

	fix := newFixture21(t)
	fix.connect(t)
	fix.frame(t, malformed)
	fix.frame(t, bootCall21)

	if got := fix.sent(t); !strings.HasPrefix(got, bootAnswered) {
		t.Errorf(notBootAnswered21, got)
	}
}

// A CALLRESULTERROR of the station is logged and gets no answer; the next CALL
// still gets its answer.
func TestCore21_TakesCallResultError(t *testing.T) {
	t.Parallel()

	fix := newFixture21(t)
	fix.connect(t)
	fix.frame(t, `[5,"boot-0","FormatViolation","",{}]`)
	fix.frame(t, bootCall21)

	if got := fix.sent(t); !strings.HasPrefix(got, bootAnswered) {
		t.Errorf(notBootAnswered21, got)
	}
}

// A SEND message gets no answer, also when it breaks the spec (Part 4, section
// 4.2.4); the next CALL still gets its answer.
func TestCore21_TakesSend(t *testing.T) {
	t.Parallel()

	for name, payload := range map[string]string{
		"valid": streamData21, "invalid": noFields21,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fix := newFixture21(t)
			fix.connect(t)
			fix.frame(t, fmt.Sprintf(
				`[6,"send-1","NotifyPeriodicEventStream",%s]`, payload,
			))
			fix.frame(t, bootCall21)

			if got := fix.sent(t); !strings.HasPrefix(got, bootAnswered) {
				t.Errorf(notBootAnswered21, got)
			}
		})
	}
}

// closedStore21 cannot read a Charging Station.
type closedStore21 struct {
	store.Store
}

func (closedStore21) ChargingStation(
	context.Context, ocpp21j.ChargingStationIdentity,
) (chargingstation.ChargingStation, error) {
	return chargingstation.ChargingStation{}, errStoreClosed
}

// The data of a stream is an event (use case N11). A SEND message that breaks
// the spec is dropped, and a fault of the store is not.
func TestHandleSend21(t *testing.T) {
	t.Parallel()

	const (
		oneEvent = 1
		first    = 0
	)

	station, err := ocpp21j.NewChargingStationIdentity(stationID)
	if err != nil {
		t.Fatalf("NewChargingStationIdentity: %v", err)
	}

	kept, now := memstore.New(), time.Now()
	valid := send21(t, ocpp21j.ActionNotifyPeriodicEventStream, streamData21)
	record := newRecording()
	providers := record.providers()
	providers.Payloads = true

	messages := record21(portsOf(providers, record.logger()))
	take := handleSend21(kept, messages)

	for _, message := range []ocpp21j.Send{
		valid,
		send21(t, ocpp21j.ActionNotifyPeriodicEventStream, noFields21),
		send21(t, ocpp21j.ActionHeartbeat, noFields21),
	} {
		err = take(t.Context(), station, message, now)
		if err != nil {
			t.Errorf("%s: %v, want no error", message.Payload(), err)
		}
	}

	saved := kept.Events()
	if len(saved) != oneEvent || !saved[first].ReceivedAt.Equal(now) {
		t.Errorf("saved %v, want one event at %v", saved, now)
	}

	err = handleSend21(
		closedStore21{Store: kept}, messages,
	)(t.Context(), station, valid, now)
	if !errors.Is(err, errStoreClosed) {
		t.Errorf("closed store: %v, want %v", err, errStoreClosed)
	}

	checkSends(t, record)
}

// checkSends checks the telemetry of TestHandleSend21.
func checkSends(t *testing.T, record recording) {
	t.Helper()

	want := []string{
		"Heartbeat received dropped",
		"NotifyPeriodicEventStream received dropped",
		"NotifyPeriodicEventStream received failed",
		"NotifyPeriodicEventStream received taken",
	}

	got := record.series(t, ocpp21)
	if !slices.Equal(got, want) {
		t.Errorf("series = %q, want %q", got, want)
	}

	taken := record.named(t, "take NotifyPeriodicEventStream")
	if taken.Status().Code != otelcodes.Unset {
		t.Errorf("status = %v, want none for a message taken", taken.Status())
	}

	dropped := record.named(t, "take Heartbeat")
	if !slices.Contains(dropped.Attributes(), requestAttr.String(noFields21)) {
		t.Errorf("attributes = %v, want the payload", dropped.Attributes())
	}

	if dropped.Status().Code != otelcodes.Error {
		t.Errorf("status = %v, want Error for one dropped", dropped.Status())
	}

	logs := record.logs.String()
	if !strings.Contains(logs, `"msg":"SEND message dropped"`) {
		t.Errorf("log has no dropped message: %s", logs)
	}
}

func send21(
	t *testing.T, action ocpp21j.Action, payload string,
) ocpp21j.Send {
	t.Helper()

	messageId, err := ocpp21j.NewMessageId("send-1")
	if err != nil {
		t.Fatalf("NewMessageId: %v", err)
	}

	message, err := ocpp21j.NewSend(
		messageId, action, json.RawMessage(payload),
	)
	if err != nil {
		t.Fatalf("NewSend: %v", err)
	}

	return message
}

// A CALLRESULT that breaks the spec gets a CALLRESULTERROR (Part 2, Generic
// Requirements, FR.06), and the command fails.
func TestCore21_RefusesInvalidResult(t *testing.T) {
	t.Parallel()

	fix := newFixture21(t)
	fix.connect(t)

	answers := make(chan error, oneAnswer)

	go func() {
		_, err := commandpb.NewCommandServiceClient(fix.conn).ClearCache(
			context.Background(), &commandpb.ClearCacheRequest{
				StationId: stationID, CustomData: nil,
			},
		)
		answers <- err
	}()

	fix.answer21(t, ocpp21j.ActionClearCache, `{"status":"Done"}`)

	got := fix.sent(t)
	if !strings.HasPrefix(got, `[5,`) ||
		!strings.Contains(got, `"PropertyConstraintViolation"`) {
		t.Errorf("sent %s, want a CALLRESULTERROR", got)
	}

	err := <-answers
	if status.Code(err) != codes.Internal {
		t.Errorf("ClearCache: %v, want Internal", err)
	}
}

// A command to a station without an open connection fails at once with
// Unavailable.
func TestCore21_CommandToOfflineStation(t *testing.T) {
	t.Parallel()

	fix := newFixture21(t)

	_, err := commandpb.NewCommandServiceClient(fix.conn).ClearCache(
		t.Context(), &commandpb.ClearCacheRequest{
			StationId: stationID, CustomData: nil,
		},
	)
	if status.Code(err) != codes.Unavailable {
		t.Errorf("ClearCache: %v, want Unavailable", err)
	}
}

// discardSender21 takes every frame and sends nothing.
type discardSender21 struct{}

func (discardSender21) Send(
	context.Context, session21.Connection, []byte,
) error {
	return nil
}

// The Caller of the Command service maps the session's errors to the
// service's: ErrOffline to ErrNotConnected, ErrNoAnswer to ErrNoAnswer.
func TestCaller21_Errors(t *testing.T) {
	t.Parallel()

	runner := session21.New(session21.Config{
		Store:      new(ocppcore.MemoryStore),
		Sender:     discardSender21{},
		Handle:     nil,
		HandleSend: nil,
		Sending:    nil,
		Check:      nil,
		Answered:   nil,
		Lock:       nil,
		Timeout:    shortWait,
		Now:        nil,
	})
	caller := caller21{
		runner: runner, record: record21(portsOf(noRecord(), quiet())),
	}

	station, err := ocpp21j.NewChargingStationIdentity(stationID)
	if err != nil {
		t.Fatalf("NewChargingStationIdentity: %v", err)
	}

	messageId, err := ocpp21j.NewMessageId("clear-1")
	if err != nil {
		t.Fatalf("NewMessageId: %v", err)
	}

	call, err := ocpp21j.NewCall(
		messageId, ocpp21j.ActionClearCache, json.RawMessage(noFields21),
	)
	if err != nil {
		t.Fatalf("NewCall: %v", err)
	}

	_, err = caller.Call(t.Context(), station, call)
	if !errors.Is(err, command.ErrNotConnected) {
		t.Errorf("offline: %v, want %v", err, command.ErrNotConnected)
	}

	err = runner.Open(t.Context(), session21.Connection{
		Identity: station, ConnectionId: connID,
	})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	_, err = caller.Call(t.Context(), station, call)
	if !errors.Is(err, command.ErrNoAnswer) {
		t.Errorf("no answer: %v, want %v", err, command.ErrNoAnswer)
	}
}
