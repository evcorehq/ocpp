//go:build !unit && !integration

package events_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/evcorehq/ocpp/grpc21/events"
	"github.com/evcorehq/ocpp/grpc21/internal/pbconv"
	"github.com/evcorehq/ocpp/grpc21/internal/testutil"
	domain "github.com/evcorehq/ocpp21/events"
	"github.com/evcorehq/ocpp21j"
	shared "github.com/evcorehq/ocppapi/events"
	pb "github.com/evcorehq/ocppapi/ocpp21/events"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

const (
	root      = ".."
	stationId = "CS001"
	goingAway = 1001
	noFields  = `{}`
	// now is 2026-12-25T10:00:00Z in milliseconds.
	now = 1798192800000
)

func receivedAt() time.Time {
	return time.UnixMilli(now)
}

func newEvent(t *testing.T, fact domain.Event) (*shared.Event, error) {
	t.Helper()

	//nolint:wrapcheck // the test checks the error itself
	return events.NewEvent(domain.Record{
		Identity:   testutil.Identity(t, stationId),
		Event:      fact,
		ReceivedAt: receivedAt(),
	})
}

// bodyOf returns the message in the body of the event.
//
//nolint:ireturn // protoreflect gives a message as an interface.
func bodyOf(t *testing.T, event *shared.Event) protoreflect.Message {
	t.Helper()

	message := event.GetOcpp21().ProtoReflect()

	field := message.WhichOneof(message.Descriptor().Oneofs().ByName("body"))
	if field == nil {
		t.Fatal("the event has no body")
	}

	return message.Get(field).Message()
}

func checkMessage(t *testing.T, got proto.Message, want json.RawMessage) {
	t.Helper()

	text, err := pbconv.ToJSON(got)
	testutil.NoError(t, err)

	testutil.CheckJSON(t, text, want)
}

// The body of an event has every field of the request of the spec.
func TestNewEvent_everyRequest(t *testing.T) {
	t.Parallel()

	for _, action := range []ocpp21j.Action{
		ocpp21j.ActionFirmwareStatusNotification,
		ocpp21j.ActionLogStatusNotification,
		ocpp21j.ActionMeterValues,
		ocpp21j.ActionNotifyCustomerInformation,
		ocpp21j.ActionNotifyDisplayMessages,
		ocpp21j.ActionNotifyEvent,
		ocpp21j.ActionNotifyMonitoringReport,
		ocpp21j.ActionNotifyReport,
		ocpp21j.ActionReservationStatusUpdate,
		ocpp21j.ActionSecurityEventNotification,
		ocpp21j.ActionStatusNotification,
		ocpp21j.ActionBatterySwap,
		ocpp21j.ActionClearedChargingLimit,
		ocpp21j.ActionClosePeriodicEventStream,
		ocpp21j.ActionNotifyChargingLimit,
		ocpp21j.ActionNotifyDERAlarm,
		ocpp21j.ActionNotifyDERStartStop,
		ocpp21j.ActionNotifyPriorityCharging,
		ocpp21j.ActionPublishFirmwareStatusNotification,
		ocpp21j.ActionReportChargingProfiles,
		ocpp21j.ActionReportDERControl,
	} {
		t.Run(action.String(), func(t *testing.T) {
			t.Parallel()

			sample := testutil.Payload(t, root, action.String()+"Request")

			event, err := newEvent(t, domain.MessageReceived{
				Action: action, Request: sample.Full,
				Response: json.RawMessage(noFields),
			})
			testutil.NoError(t, err)

			if event.GetStationId() != stationId ||
				!event.GetReceivedAt().AsTime().Equal(receivedAt()) {
				t.Errorf("got %v", event)
			}

			checkMessage(t, bodyOf(t, event).Interface(), sample.Full)
		})
	}
}

// The CSMS chose the response to these messages, so the event has both.
func TestNewEvent_withResponse(t *testing.T) {
	t.Parallel()

	for _, action := range []ocpp21j.Action{
		ocpp21j.ActionBootNotification,
		ocpp21j.ActionDataTransfer,
		ocpp21j.ActionTransactionEvent,
		ocpp21j.ActionNotifyEVChargingNeeds,
		ocpp21j.ActionNotifyEVChargingSchedule,
		ocpp21j.ActionNotifySettlement,
		ocpp21j.ActionOpenPeriodicEventStream,
	} {
		t.Run(action.String(), func(t *testing.T) {
			t.Parallel()

			request := testutil.Payload(t, root, action.String()+"Request")
			response := testutil.Payload(t, root, action.String()+"Response")

			event, err := newEvent(t, domain.MessageReceived{
				Action: action, Request: request.Full,
				Response: response.Full,
			})
			testutil.NoError(t, err)

			body := bodyOf(t, event)
			fields := body.Descriptor().Fields()

			for name, want := range map[protoreflect.Name]json.RawMessage{
				"request": request.Full, "response": response.Full,
			} {
				part := body.Get(fields.ByName(name)).Message()
				checkMessage(t, part.Interface(), want)
			}
		})
	}
}

// A SEND message has no answer, and its name has no suffix.
func TestNewEvent_send(t *testing.T) {
	t.Parallel()

	sample := testutil.Payload(t, root, "NotifyPeriodicEventStream")

	event, err := newEvent(t, domain.MessageReceived{
		Action:  ocpp21j.ActionNotifyPeriodicEventStream,
		Request: sample.Full, Response: nil,
	})
	testutil.NoError(t, err)

	checkMessage(t, bodyOf(t, event).Interface(), sample.Full)
}

func TestNewEvent_connection(t *testing.T) {
	t.Parallel()

	event, err := newEvent(
		t,
		domain.Disconnected{Code: goingAway, Reason: "gone"},
	)

	got := event.GetOcpp21().GetDisconnected()
	if err != nil || got.GetCode() != goingAway || got.GetReason() != "gone" {
		t.Errorf("got %v, %v", event, err)
	}
}

func TestNewEvent_callRefused(t *testing.T) {
	t.Parallel()

	const payload = `{"a": 1}`

	messageId, err := ocpp21j.NewMessageId("m1")
	testutil.NoError(t, err)

	event, err := newEvent(t, domain.CallRefused{
		Action: ocpp21j.ActionHeartbeat, MessageId: messageId,
		ErrorCode:        ocpp21j.ErrorCodeProtocolError,
		ErrorDescription: "a: not allowed", Payload: json.RawMessage(payload),
	})
	testutil.NoError(t, err)

	want := &pb.CallRefused{
		Action: "Heartbeat", MessageId: "m1", ErrorCode: "ProtocolError",
		ErrorDescription: "a: not allowed", Payload: payload,
	}
	if got := event.GetOcpp21().GetCallRefused(); !proto.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

type otherEvent struct{}

func (otherEvent) EventName() string { return "Other" }

func TestNewEvent_fails(t *testing.T) {
	t.Parallel()

	message := func(action ocpp21j.Action, request string) domain.Event {
		return domain.MessageReceived{
			Action: action, Request: json.RawMessage(request),
			Response: json.RawMessage(noFields),
		}
	}

	for name, fact := range map[string]domain.Event{
		"other event":  otherEvent{},
		"other action": message(ocpp21j.ActionHeartbeat, noFields),
		"no JSON":      message(ocpp21j.ActionMeterValues, `{`),
		"no JSON, with response": message(
			ocpp21j.ActionBootNotification, `{`,
		),
	} {
		_, err := newEvent(t, fact)
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
