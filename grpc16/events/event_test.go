//go:build !functional && !integration

package events_test

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/evcorehq/ocpp/grpc16/events"
	"github.com/evcorehq/ocpp16/chargepoint"
	domain "github.com/evcorehq/ocpp16/events"
	"github.com/evcorehq/ocpp16/transaction"
	"github.com/evcorehq/ocpp16j"
	"github.com/evcorehq/ocpp16messages/bootnotification"
	"github.com/evcorehq/ocpp16messages/datatransfer"
	"github.com/evcorehq/ocpp16messages/diagnosticsstatusnotification"
	"github.com/evcorehq/ocpp16messages/firmwarestatusnotification"
	"github.com/evcorehq/ocpp16messages/logstatusnotification"
	"github.com/evcorehq/ocpp16messages/metervalues"
	"github.com/evcorehq/ocpp16messages/securityeventnotification"
	"github.com/evcorehq/ocpp16messages/signedfirmwarestatusnotification"
	"github.com/evcorehq/ocpp16messages/starttransaction"
	"github.com/evcorehq/ocpp16messages/statusnotification"
	"github.com/evcorehq/ocpp16messages/stoptransaction"
	shared "github.com/evcorehq/ocppapi/events"
	pb "github.com/evcorehq/ocppapi/ocpp16/events"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	identity = "CP001"
	// normalClosure is the close code 1000 (RFC 6455, section 7.4.1).
	normalClosure = 1000
)

// message returns the OCPP 1.6 message of a payload.
//
//nolint:ireturn // P is a message type.
func message[P ocpp16j.Payload](t *testing.T, payload string) P {
	t.Helper()

	decoded, err := ocpp16j.DecodePayload[P](json.RawMessage(payload))
	if err != nil {
		t.Fatal(err)
	}

	return decoded
}

func receivedAt(t *testing.T) time.Time {
	t.Helper()

	at, err := time.Parse(time.RFC3339, "2026-12-21T10:00:01Z")
	if err != nil {
		t.Fatal(err)
	}

	return at
}

type eventCase struct {
	event domain.Event
	name  string
	// want is the event in protobuf JSON, without station and time.
	want string
}

// connectionCases holds the events of OCPP-J 1.6: the connection (section 3)
// and a refused Call (section 4.2.3).
func connectionCases() []eventCase {
	return []eventCase{
		{
			name: "connected",
			event: chargepoint.Connected{
				Identity: identity, Subprotocol: "ocpp1.6",
			},
			want: `{"connected":{"subprotocol":"ocpp1.6"}}`,
		},
		{
			name: "disconnected",
			event: chargepoint.Disconnected{
				Identity: identity, Code: normalClosure, Reason: "bye",
			},
			want: `{"disconnected":{"code":1000,"reason":"bye"}}`,
		},
		{
			name: "call refused",
			event: chargepoint.CallRefused{
				Identity: identity, Action: "Heartbeat", UniqueId: "7",
				ErrorCode: "FormationViolation", ErrorDescription: "a: no",
				Payload: json.RawMessage(`{"a": 1}`),
			},
			want: `{"callRefused":{"action":"Heartbeat","uniqueId":"7",
				"errorCode":"FormationViolation","errorDescription":"a: no",
				"payload":"{\"a\": 1}"}}`,
		},
	}
}

// bootCases holds the events of a BootNotification, with every field and
// with the required fields only.
func bootCases(t *testing.T) []eventCase {
	t.Helper()

	const bootConf = `{"status":"Accepted","interval":300,` +
		`"currentTime":"2026-12-21T10:00:00Z"}`

	return []eventCase{
		{
			name: "boot, every field",
			event: chargepoint.Booted{
				Identity: identity,
				Request: message[bootnotification.Req](t, `{
					"chargeBoxSerialNumber":"box","chargePointModel":"model",
					"chargePointSerialNumber":"serial",
					"chargePointVendor":"vendor","firmwareVersion":"1.0",
					"iccid":"iccid","imsi":"imsi",
					"meterSerialNumber":"meter","meterType":"type"}`),
				Response: message[bootnotification.Conf](t, bootConf),
			},
			want: `{"bootNotification":{
				"chargeBoxSerialNumber":"box","chargePointModel":"model",
				"chargePointSerialNumber":"serial",
				"chargePointVendor":"vendor","firmwareVersion":"1.0",
				"iccid":"iccid","imsi":"imsi","meterSerialNumber":"meter",
				"meterType":"type","interval":300,
				"status":"REGISTRATION_STATUS_ACCEPTED"}}`,
		},
		{
			name: "boot, required fields",
			event: chargepoint.Booted{
				Identity: identity,
				Request: message[bootnotification.Req](t, `{
					"chargePointModel":"model","chargePointVendor":"vendor"}`),
				Response: message[bootnotification.Conf](t, bootConf),
			},
			want: `{"bootNotification":{"chargePointModel":"model",
				"chargePointVendor":"vendor","interval":300,
				"status":"REGISTRATION_STATUS_ACCEPTED"}}`,
		},
	}
}

// reportCases holds the events of the other messages of a Charge Point
// outside a transaction.
func reportCases(t *testing.T) []eventCase {
	t.Helper()

	return []eventCase{
		{
			name: "status, every field",
			event: chargepoint.StatusReported{
				Identity: identity,
				Request: message[statusnotification.Req](t, `{
					"connectorId":1,"errorCode":"GroundFailure",
					"info":"info","status":"Faulted",
					"timestamp":"2026-12-21T10:00:00.5Z","vendorId":"v",
					"vendorErrorCode":"e"}`),
				ReceivedAt: receivedAt(t),
			},
			want: `{"statusNotification":{"connectorId":1,
				"errorCode":"CHARGE_POINT_ERROR_CODE_GROUND_FAILURE",
				"info":"info","status":"CHARGE_POINT_STATUS_FAULTED",
				"timestamp":"2026-12-21T10:00:00.5Z","vendorId":"v",
				"vendorErrorCode":"e"}}`,
		},
		{
			name: "status, required fields",
			event: chargepoint.StatusReported{
				Identity: identity,
				Request: message[statusnotification.Req](t, `{
					"connectorId":0,"errorCode":"NoError",
					"status":"Available"}`),
				ReceivedAt: receivedAt(t),
			},
			want: `{"statusNotification":{
				"errorCode":"CHARGE_POINT_ERROR_CODE_NO_ERROR",
				"status":"CHARGE_POINT_STATUS_AVAILABLE"}}`,
		},
		{
			name: "meter values outside a transaction",
			event: chargepoint.MeterValuesRecorded{
				Identity: identity,
				Request: message[metervalues.Req](t, `{"connectorId":1,
					"meterValue":[{"timestamp":"2026-12-21T10:00:00Z",
					"sampledValue":[{"value":"5"}]}]}`),
			},
			want: `{"meterValues":{"connectorId":1,"meterValue":[{
				"timestamp":"2026-12-21T10:00:00Z",
				"sampledValue":[{"value":"5"}]}]}}`,
		},
		{
			name: "data transfer",
			event: chargepoint.DataTransferred{
				Identity: identity,
				Request: message[datatransfer.Req](t, `{"vendorId":"v",
					"messageId":"m","data":"in"}`),
				Response: message[datatransfer.Conf](t, `{
					"status":"Accepted","data":"out"}`),
			},
			want: `{"dataTransfer":{"vendorId":"v","messageId":"m",
				"data":"in","status":"DATA_TRANSFER_STATUS_ACCEPTED",
				"responseData":"out"}}`,
		},
	}
}

// progressCases holds the events of sections 4.4 and 4.5.
func progressCases(t *testing.T) []eventCase {
	t.Helper()

	return []eventCase{
		{
			name: "diagnostics status",
			event: chargepoint.DiagnosticsStatusReported{
				Identity: identity,
				Request: message[diagnosticsstatusnotification.Req](
					t, `{"status":"UploadFailed"}`,
				),
			},
			want: `{"diagnosticsStatusNotification":{
				"status":"DIAGNOSTICS_STATUS_UPLOAD_FAILED"}}`,
		},
		{
			name: "firmware status",
			event: chargepoint.FirmwareStatusReported{
				Identity: identity,
				Request: message[firmwarestatusnotification.Req](
					t, `{"status":"Installed"}`,
				),
			},
			want: `{"firmwareStatusNotification":{
				"status":"FIRMWARE_STATUS_INSTALLED"}}`,
		},
	}
}

func securityCases(t *testing.T) []eventCase {
	t.Helper()

	return []eventCase{
		{
			name: "security event",
			event: chargepoint.SecurityEventReported{
				Identity: identity,
				Request: message[securityeventnotification.Req](
					t, `{"type":"TamperDetectionActivated",
					"timestamp":"2026-12-21T10:00:00Z","techInfo":"door"}`,
				),
			},
			want: `{"securityEventNotification":{
				"type":"TamperDetectionActivated",
				"timestamp":"2026-12-21T10:00:00Z","techInfo":"door"}}`,
		},
		{
			name: "log status",
			event: chargepoint.LogStatusReported{
				Identity: identity,
				Request: message[logstatusnotification.Req](
					t, `{"status":"Uploaded","requestId":5}`,
				),
			},
			want: `{"logStatusNotification":{"requestId":5,
				"status":"UPLOAD_LOG_STATUS_ENUM_TYPE_UPLOADED"}}`,
		},
		{
			name: "signed firmware status",
			event: chargepoint.SignedFirmwareStatusReported{
				Identity: identity,
				Request: message[signedfirmwarestatusnotification.Req](
					t, `{"status":"SignatureVerified"}`,
				),
			},
			want: `{"signedFirmwareStatusNotification":{
				"status":"FIRMWARE_STATUS_ENUM_TYPE_SIGNATURE_VERIFIED"}}`,
		},
	}
}

func startCases(t *testing.T) []eventCase {
	t.Helper()

	_, started := transaction.Start(
		identity,
		message[starttransaction.Req](t, `{"connectorId":1,"idTag":"TAG",
			"meterStart":100,"reservationId":7,
			"timestamp":"2026-12-21T10:00:00Z"}`),
		message[starttransaction.Conf](t, `{"transactionId":42,"idTagInfo":{
			"status":"Accepted","parentIdTag":"PARENT",
			"expiryDate":"2027-01-01T00:00:00Z"}}`),
	)

	values := message[metervalues.Req](t, `{"connectorId":1,
		"transactionId":42,"meterValue":[{"timestamp":"2026-12-21T10:00:00Z",
		"sampledValue":[{"value":"5","unit":"kWh"}]}]}`)

	return []eventCase{
		{
			name:  "start",
			event: started,
			want: `{"startTransaction":{"connectorId":1,"idTag":"TAG",
				"meterStart":100,"reservationId":7,"transactionId":42,
				"timestamp":"2026-12-21T10:00:00Z","idTagInfo":{
				"status":"AUTHORIZATION_STATUS_ACCEPTED",
				"parentIdTag":"PARENT","expiryDate":"2027-01-01T00:00:00Z"}}}`,
		},
		{
			name: "meter values of a transaction",
			event: transaction.MeterValuesRecorded{
				ChargePoint:   identity,
				TransactionId: started.TransactionId,
				Request:       values,
			},
			want: `{"meterValues":{"connectorId":1,"transactionId":42,
				"meterValue":[{"timestamp":"2026-12-21T10:00:00Z",
				"sampledValue":[{"value":"5",
				"unit":"UNIT_OF_MEASURE_KWH"}]}]}}`,
		},
	}
}

func stopCases(t *testing.T) []eventCase {
	t.Helper()

	return []eventCase{
		{
			name: "stop, every field",
			event: transaction.Stopped{
				ChargePoint: identity,
				Request: message[stoptransaction.Req](t, `{"idTag":"TAG",
					"meterStop":130,"timestamp":"2026-12-21T10:00:00Z",
					"transactionId":42,"reason":"Remote","transactionData":[{
					"timestamp":"2026-12-21T10:00:00Z",
					"sampledValue":[{"value":"5"}]}]}`),
				Response: message[stoptransaction.Conf](t, `{"idTagInfo":{
					"status":"Invalid"}}`),
			},
			want: `{"stopTransaction":{"idTag":"TAG","meterStop":130,
				"timestamp":"2026-12-21T10:00:00Z","transactionId":42,
				"reason":"REASON_REMOTE","transactionData":[{
				"timestamp":"2026-12-21T10:00:00Z",
				"sampledValue":[{"value":"5"}]}],
				"idTagInfo":{"status":"AUTHORIZATION_STATUS_INVALID"}}}`,
		},
		{
			name: "stop, required fields",
			event: transaction.Stopped{
				ChargePoint: identity,
				Request: message[stoptransaction.Req](t, `{"meterStop":130,
					"timestamp":"2026-12-21T10:00:00Z","transactionId":42}`),
				Response: message[stoptransaction.Conf](t, `{}`),
			},
			want: `{"stopTransaction":{"meterStop":130,
				"timestamp":"2026-12-21T10:00:00Z","transactionId":42}}`,
		},
	}
}

// checkEvent checks the proto form of the event of test.
func checkEvent(t *testing.T, test eventCase) {
	t.Helper()

	got, err := events.NewEvent(domain.Record{
		Event: test.event, ReceivedAt: receivedAt(t),
	})
	if err != nil {
		t.Fatal(err)
	}

	body := new(pb.Event)

	err = protojson.Unmarshal([]byte(test.want), body)
	if err != nil {
		t.Fatal(err)
	}

	want := &shared.Event{
		EventId: "", StationId: identity,
		ReceivedAt: timestamppb.New(receivedAt(t)),
		Body:       &shared.Event_Ocpp16{Ocpp16: body},
	}

	if !proto.Equal(got, want) {
		t.Errorf("NewEvent = %v, want %v", got, want)
	}
}

// Each domain event keeps every field of its messages. The event id is
// empty.
func TestNewEvent(t *testing.T) {
	t.Parallel()

	for _, test := range slices.Concat(
		connectionCases(), bootCases(t), reportCases(t),
		progressCases(t), securityCases(t), startCases(t), stopCases(t),
	) {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			checkEvent(t, test)
		})
	}
}

// otherEvent is an event that the Events API has no message for.
type otherEvent struct{ chargepoint.Connected }

func TestNewEvent_unknown(t *testing.T) {
	t.Parallel()

	_, err := events.NewEvent(domain.Record{
		Event: new(otherEvent), ReceivedAt: receivedAt(t),
	})
	if !errors.Is(err, events.ErrUnknownEvent) {
		t.Errorf("NewEvent = %v, want ErrUnknownEvent", err)
	}
}
