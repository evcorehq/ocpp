//go:build !functional && !integration

package pbconv

import (
	"testing"

	"github.com/evcorehq/ocpp16j"
	"github.com/evcorehq/ocpp16messages/metervalues"
	"github.com/evcorehq/ocpp16messages/starttransaction"
	"github.com/evcorehq/ocpp16messages/statusnotification"
	"github.com/evcorehq/ocppapi/ocpp16/events"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// unmarshal is the format of the error of a payload that cannot be read.
const unmarshal = "Unmarshal: %v"

// wantProto checks that message has the fields in text.
func wantProto(t *testing.T, message, want proto.Message, text string) {
	t.Helper()

	err := protojson.Unmarshal([]byte(text), want)
	if err != nil {
		t.Fatalf(unmarshal, err)
	}

	if !proto.Equal(message, want) {
		t.Errorf("got %v, want %v", message, want)
	}
}

// Each field of StatusNotification.req (section 6.47) has its field in the
// proto.
func TestStatusNotification(t *testing.T) {
	t.Parallel()

	request, err := ocpp16j.DecodePayload[statusnotification.Req](
		[]byte(`{"connectorId":1,` +
			`"errorCode":"OtherError","info":"i","status":"Faulted",` +
			`"timestamp":"2026-12-29T10:00:00Z","vendorId":"v",` +
			`"vendorErrorCode":"E1"}`),
	)
	if err != nil {
		t.Fatalf(unmarshal, err)
	}

	wantProto(t, StatusNotification(request), new(events.StatusNotification),
		`{"connectorId":1,`+
			`"errorCode":"CHARGE_POINT_ERROR_CODE_OTHER_ERROR","info":"i",`+
			`"status":"CHARGE_POINT_STATUS_FAULTED",`+
			`"timestamp":"2026-12-29T10:00:00Z","vendorId":"v",`+
			`"vendorErrorCode":"E1"}`)
}

// The event of a started transaction has the request and the answer (sections
// 6.45 and 6.46).
func TestStartTransaction(t *testing.T) {
	t.Parallel()

	request, err := ocpp16j.DecodePayload[starttransaction.Req](
		[]byte(`{"connectorId":1,"idTag":"A",` +
			`"meterStart":5,"reservationId":7,` +
			`"timestamp":"2026-12-29T10:00:00Z"}`),
	)
	if err != nil {
		t.Fatalf("Unmarshal request: %v", err)
	}

	response, err := ocpp16j.DecodePayload[starttransaction.Conf](
		[]byte(`{"transactionId":42,"idTagInfo":{` +
			`"status":"Accepted","parentIdTag":"P",` +
			`"expiryDate":"2026-12-30T10:00:00Z"}}`),
	)
	if err != nil {
		t.Fatalf("Unmarshal response: %v", err)
	}

	wantProto(t, StartTransaction(request, response),
		new(events.StartTransaction),
		`{"connectorId":1,"idTag":"A","meterStart":5,"reservationId":7,`+
			`"timestamp":"2026-12-29T10:00:00Z","transactionId":42,`+
			`"idTagInfo":{"status":"AUTHORIZATION_STATUS_ACCEPTED",`+
			`"parentIdTag":"P","expiryDate":"2026-12-30T10:00:00Z"}}`)
}

// Each field of a MeterValue (sections 7.33 and 7.43) has its field in the
// proto, and a field that is not sent is UNSPECIFIED.
func TestMeterValues(t *testing.T) {
	t.Parallel()

	request, err := ocpp16j.DecodePayload[metervalues.Req](
		[]byte(`{"connectorId":1,"meterValue":[{` +
			`"timestamp":"2026-12-29T10:00:00Z","sampledValue":[` +
			`{"value":"1.5"},{"value":"2","context":"Sample.Clock",` +
			`"format":"SignedData","measurand":"Voltage","phase":"L1-N",` +
			`"location":"EV","unit":"V"}]}]}`),
	)
	if err != nil {
		t.Fatalf(unmarshal, err)
	}

	got := new(events.MeterValues)
	got.ConnectorId = request.ConnectorId().Value()
	got.MeterValue = MeterValues(request.MeterValue())

	wantProto(t, got, new(events.MeterValues),
		`{"connectorId":1,"meterValue":[{`+
			`"timestamp":"2026-12-29T10:00:00Z",`+
			`"sampledValue":[{"value":"1.5"},{"value":"2",`+
			`"context":"READING_CONTEXT_SAMPLE_CLOCK",`+
			`"format":"VALUE_FORMAT_SIGNED_DATA",`+
			`"measurand":"MEASURAND_VOLTAGE","phase":"PHASE_L1_N",`+
			`"location":"LOCATION_EV","unit":"UNIT_OF_MEASURE_V"}]}]}`)
}
