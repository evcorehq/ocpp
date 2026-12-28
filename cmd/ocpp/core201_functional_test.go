//go:build !unit && !integration

package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/evcorehq/ocpp/grpc201/command"
	"github.com/evcorehq/ocpp/session201"
	domain "github.com/evcorehq/ocpp201/events"
	"github.com/evcorehq/ocpp201/memstore"
	"github.com/evcorehq/ocpp201j"
	commandpb "github.com/evcorehq/ocppapi/ocpp201/command"
	datapb "github.com/evcorehq/ocppapi/ocpp201/data"
	eventspb "github.com/evcorehq/ocppapi/ocpp201/events"
	"github.com/evcorehq/ocppapi/ocpp201/types"
	"github.com/evcorehq/ocppcore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
)

const ocpp201 = "ocpp2.0.1"

// Frames of the Charging Station, in the layout of OCPP-J 2.0.1 section 4.2,
// with the payloads of OCPP 2.0.1 part 2, section 1.
const (
	bootCall201 = `[2,"boot-1","BootNotification",{"reason":"PowerUp",` +
		`"chargingStation":{"model":"SingleSocket","vendorName":"VendorX"}}]`
	heartbeatCall201 = `[2,"hb-1","Heartbeat",{}]`
	nextHeartbeat201 = `[2,"hb-2","Heartbeat",{}]`
	triggerRequest   = "TriggerMessage"
	bootAnswered     = `[3,"boot-1",{`
	limitCall201     = `[2,"limit-1","NotifyChargingLimit",` +
		`{"chargingLimit":{"chargingLimitSource":"EMS"}}]`
	certificateCall201 = `[2,"ev-1","Get15118EVCertificate",` +
		`{"iso15118SchemaVersion":"urn:iso:15118:2:2013:MsgDef",` +
		`"action":"Install","exiRequest":"gJgC"}]`
	ocspCall201 = `[2,"ocsp-1","GetCertificateStatus",{"ocspRequestData":` +
		`{"hashAlgorithm":"SHA256","issuerNameHash":"1e5f",` +
		`"issuerKeyHash":"4463","serialNumber":"1f3a",` +
		`"responderURL":"http://ocsp.example.com"}}]`
	needsCall201 = `[2,"needs-1","NotifyEVChargingNeeds",{"evseId":1,` +
		`"chargingNeeds":{"requestedEnergyTransfer":"AC_three_phase"}}]`
)

// memoryStore201 keeps the OCPP 2.0.1 state and events in memory.
type memoryStore201 struct {
	*memstore.Store
}

func (memoryStore201) SaveConnectionEvent(
	context.Context, string, domain.Record,
) error {
	return nil
}

// After gives no event: the tests of package postgres cover the log.
func (memoryStore201) After(
	context.Context, string, int,
) ([]*eventspb.Event, error) {
	return nil, nil
}

func memoryStores201() stores201 {
	store := memoryStore201{Store: memstore.New()}

	return stores201{Store: store, Events: store}
}

// newFixture201 plays a station that offers both versions, OCPP 2.0.1 first.
func newFixture201(t *testing.T) fixture {
	t.Helper()

	fix := newFixture(t)
	fix.offered = []string{ocpp201, ocpp16}
	fix.version = ocpp201

	return fix
}

// Without a CSMS the core answers Pending to a BootNotification (ADR 0017),
// and the Data API gives what the station reported (B01).
func TestCore201_AnswersBootNotification(t *testing.T) {
	t.Parallel()

	fix := newFixture201(t)
	fix.connect(t)
	fix.frame(t, bootCall201)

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
func TestCore201_TriggerOpensPendingStation(t *testing.T) {
	t.Parallel()

	fix := newFixture201(t)
	fix.connect(t)
	fix.frame(t, bootCall201)
	fix.sent(t)
	fix.frame(t, heartbeatCall201)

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
				Evse:       nil,
				CustomData: nil,
			},
		)
		answers <- err
	}()

	fix.accept(t, triggerRequest)

	err := <-answers
	if err != nil {
		t.Fatalf("TriggerMessage: %v", err)
	}

	fix.frame(t, nextHeartbeat201)

	if got := fix.sent(t); !strings.HasPrefix(got, `[3,"hb-2",{`) {
		t.Errorf("sent %s, want the answer of the Heartbeat", got)
	}
}

// A CSMS SHALL accept a station before it starts a transaction (B02.FR.05).
func TestCore201_NoTransactionWhilePending(t *testing.T) {
	t.Parallel()

	const remoteStart = 7

	fix := newFixture201(t)
	fix.connect(t)
	fix.frame(t, bootCall201)
	fix.sent(t)

	request := new(commandpb.RequestStartTransactionRequest)
	request.StationId = stationID
	request.RemoteStartId = remoteStart
	request.IdToken = &types.IdTokenType{ //nolint:exhaustruct_v5 // optional
		IdToken: "04A1B2C3",
		Type:    types.IdTokenEnumType_ID_TOKEN_ENUM_TYPE_ISO14443,
	}

	_, err := commandpb.NewCommandServiceClient(fix.conn).
		RequestStartTransaction(t.Context(), request)
	if status.Code(err) != codes.FailedPrecondition {
		t.Errorf("RequestStartTransaction: %v, want FailedPrecondition", err)
	}
}

// The CSMS sets a charging profile (K01), and the station tells of the limit of
// an external system (K12).
func TestCore201_SmartCharging(t *testing.T) {
	t.Parallel()

	fix := newFixture201(t)
	fix.connect(t)
	fix.frame(t, limitCall201)

	if got, want := fix.sent(t), `[3,"limit-1",{}]`; got != want {
		t.Errorf("sent %s, want %s", got, want)
	}

	request := new(commandpb.SetChargingProfileRequest)

	err := protojson.Unmarshal([]byte(`{"stationId":"`+stationID+`",`+
		`"evseId":1,"chargingProfile":{"id":1,"stackLevel":0,`+
		`"chargingProfilePurpose":`+
		`"CHARGING_PROFILE_PURPOSE_ENUM_TYPE_TX_DEFAULT_PROFILE",`+
		`"chargingProfileKind":"CHARGING_PROFILE_KIND_ENUM_TYPE_RELATIVE",`+
		`"chargingSchedule":[{"id":1,`+
		`"chargingRateUnit":"CHARGING_RATE_UNIT_ENUM_TYPE_A",`+
		`"chargingSchedulePeriod":[{"startPeriod":0,"limit":"6.0"}]}]}}`),
		request)
	if err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	answers := make(chan error, oneAnswer)

	go func() {
		_, err := commandpb.NewCommandServiceClient(fix.conn).
			SetChargingProfile(context.Background(), request)
		answers <- err
	}()

	fix.accept(t, ocpp201j.ActionSetChargingProfile)

	err = <-answers
	if err != nil {
		t.Errorf("SetChargingProfile: %v", err)
	}
}

// OCPP 2.0.1 allows no space in an identity, but OCPP 1.6 does (Part 4, section
// 3.1.1).
func TestEngines_Allow(t *testing.T) {
	t.Parallel()

	var (
		older engine16
		newer engine201
	)

	if newer.Allows("CS 001") || !newer.Allows(stationID) {
		t.Error("OCPP 2.0.1 allows a wrong identity, or not a right one")
	}

	if !older.Allows("CS 001") {
		t.Error("OCPP 1.6 does not allow an identity with a space")
	}
}

// accept answers Accepted to the next CALL of the core, which must be action.
func (fix fixture) accept(t *testing.T, action ocpp201j.Action) {
	t.Helper()

	parsed, err := ocpp201j.Parse([]byte(fix.sent(t)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	call, ok := parsed.(ocpp201j.Call)
	if !ok || call.Action() != action {
		t.Fatalf("sent %v, want a CALL of %s", parsed, action)
	}

	reply, err := ocpp201j.NewCallResult(
		call.MessageId(), json.RawMessage(`{"status":"Accepted"}`),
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
func TestCore201_DropsMalformedFrame(t *testing.T) {
	t.Parallel()

	fix := newFixture201(t)
	fix.connect(t)
	fix.frame(t, malformed)
	fix.frame(t, bootCall201)

	if got := fix.sent(t); !strings.HasPrefix(got, bootAnswered) {
		t.Errorf("sent %s, want the BootNotification answer", got)
	}
}

// A command to a station without an open connection fails at once with
// Unavailable.
func TestCore201_CommandToOfflineStation(t *testing.T) {
	t.Parallel()

	fix := newFixture201(t)

	_, err := commandpb.NewCommandServiceClient(fix.conn).ClearCache(
		t.Context(), &commandpb.ClearCacheRequest{
			StationId: stationID, CustomData: nil,
		},
	)
	if status.Code(err) != codes.Unavailable {
		t.Errorf("ClearCache: %v, want Unavailable", err)
	}
}

// discardSender201 takes every frame and sends nothing.
type discardSender201 struct{}

func (discardSender201) Send(
	context.Context, session201.Connection, []byte,
) error {
	return nil
}

// The Caller of the Command service maps the session's errors to the
// service's: ErrOffline to ErrNotConnected, ErrNoAnswer to ErrNoAnswer.
func TestCaller201_Errors(t *testing.T) {
	t.Parallel()

	runner := session201.New(session201.Config{
		Store:    new(ocppcore.MemoryStore),
		Sender:   discardSender201{},
		Handle:   nil,
		Sending:  nil,
		Answered: nil,
		Lock:     nil,
		Timeout:  shortWait,
		Now:      nil,
	})
	caller := caller201{
		runner: runner, record: record201(portsOf(noRecord(), quiet())),
	}

	station, err := ocpp201j.NewChargingStationIdentity(stationID)
	if err != nil {
		t.Fatalf("NewChargingStationIdentity: %v", err)
	}

	messageId, err := ocpp201j.NewMessageId("clear-1")
	if err != nil {
		t.Fatalf("NewMessageId: %v", err)
	}

	call, err := ocpp201j.NewCall(
		messageId, ocpp201j.ActionClearCache, json.RawMessage(`{}`),
	)
	if err != nil {
		t.Fatalf("NewCall: %v", err)
	}

	_, err = caller.Call(t.Context(), station, call)
	if !errors.Is(err, command.ErrNotConnected) {
		t.Errorf("offline: %v, want %v", err, command.ErrNotConnected)
	}

	err = runner.Open(t.Context(), session201.Connection{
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

// Without a CSMS the core answers Failed to a request for a contract
// certificate and for the status of a certificate, and Rejected to the charging
// needs of an EV (ADR 0017, M06.FR.04 and K15.FR.04).
func TestCore201_ISO15118WithoutDecider(t *testing.T) {
	t.Parallel()

	fix := newFixture201(t)
	fix.connect(t)

	for _, test := range []struct{ call, want string }{
		{
			call: certificateCall201,
			want: `[3,"ev-1",{"status":"Failed","exiResponse":""}]`,
		},
		{call: ocspCall201, want: `[3,"ocsp-1",{"status":"Failed"}]`},
		{call: needsCall201, want: `[3,"needs-1",{"status":"Rejected"}]`},
	} {
		fix.frame(t, test.call)

		if got := fix.sent(t); got != test.want {
			t.Errorf("sent %s, want %s", got, test.want)
		}
	}
}
