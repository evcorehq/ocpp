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

	domain "github.com/evcorehq/ocpp21/events"
	"github.com/evcorehq/ocpp21/memstore"
	"github.com/evcorehq/ocpp21j"
	commandpb "github.com/evcorehq/ocppapi/command"
	datapb "github.com/evcorehq/ocppapi/data"
	"github.com/evcorehq/ocppapi/ocpp21/types"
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
	chainCall21 = `[2,"chain-1","GetCertificateChainStatus",` +
		`{"certificateStatusRequests":[{"source":"OCSP",` +
		`"urls":["http://ocsp.example.com"],"certificateHashData":` +
		`{"hashAlgorithm":"SHA256","issuerNameHash":"1e5f",` +
		`"issuerKeyHash":"4463","serialNumber":"1f3a"}}]}]`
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

func memoryStores21() stores21 {
	return stores21{Store: memoryStore21{Store: memstore.New()}}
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

	answer, err := datapb.NewDataServiceClient(fix.conn).GetState(
		t.Context(), &datapb.GetStateRequest{StationId: stationID},
	)
	if err != nil {
		t.Fatalf("GetState: %v", err)
	}

	const want = "VendorX"

	boot := answer.GetOcpp21().GetBootNotification()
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
				RequestedMessage: commandpb.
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

// With no Decider, the CSMS cannot get the status of a certificate (ADR 0017,
// M07.FR.02).
func TestCore21_ChainStatusWithoutDecider(t *testing.T) {
	t.Parallel()

	fix := newFixture21(t)
	fix.connect(t)
	fix.frame(t, chainCall21)

	got := fix.sent(t)
	if !strings.HasPrefix(got, `[3,"chain-1",{"certificateStatus":[{`) ||
		!strings.Contains(got, `"status":"Failed"`) {
		t.Errorf("sent %s, want status Failed for the certificate", got)
	}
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

// checkSends checks the telemetry of TestVersionEngine_Send.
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

// EnterService and Gradients exist only as default controls (R04.FR.14), so
// the core sends no scheduled control of these types.
func TestCore21_RefusesScheduledDERControl(t *testing.T) {
	t.Parallel()

	fix := newFixture21(t)
	fix.connect(t)

	for _, controlType := range []types.DERControlEnumType{
		types.DERControlEnumType_DER_CONTROL_ENUM_TYPE_ENTER_SERVICE,
		types.DERControlEnumType_DER_CONTROL_ENUM_TYPE_GRADIENTS,
	} {
		request := new(commandpb.SetDERControlRequest)
		request.StationId = stationID
		request.ControlId = "C1"
		request.ControlType = controlType

		_, err := commandpb.NewCommandServiceClient(fix.conn).SetDERControl(
			t.Context(), request,
		)
		if status.Code(err) != codes.InvalidArgument ||
			!strings.Contains(err.Error(), "R04.FR.14") {
			t.Errorf("%v: %v, want InvalidArgument by R04.FR.14",
				controlType, err)
		}
	}
}

// The CSMS must say which charging profiles to clear (K10.FR.02), so the core
// does not send an empty ClearChargingProfileRequest.
func TestCore21_RefusesToClearNothing(t *testing.T) {
	t.Parallel()

	fix := newFixture21(t)
	fix.connect(t)

	request := new(commandpb.ClearChargingProfileRequest)
	request.StationId = stationID

	_, err := commandpb.NewCommandServiceClient(
		fix.conn,
	).ClearChargingProfile(t.Context(), request)
	if status.Code(err) != codes.InvalidArgument ||
		!strings.Contains(err.Error(), "K10.FR.02") {
		t.Errorf("got %v, want InvalidArgument by K10.FR.02", err)
	}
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
