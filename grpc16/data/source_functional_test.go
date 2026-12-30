//go:build !unit && !integration

package data_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/evcorehq/ocpp/grpc16/data"
	shared "github.com/evcorehq/ocpp/grpcapi/data"
	"github.com/evcorehq/ocpp16/chargepoint"
	"github.com/evcorehq/ocpp16/memstore"
	"github.com/evcorehq/ocpp16/transaction"
	"github.com/evcorehq/ocpp16j"
	"github.com/evcorehq/ocpp16messages/bootnotification"
	"github.com/evcorehq/ocpp16messages/metervalues"
	"github.com/evcorehq/ocpp16messages/starttransaction"
	"github.com/evcorehq/ocpp16messages/statusnotification"
	"github.com/evcorehq/ocpp16messages/stoptransaction"
	types "github.com/evcorehq/ocpp16types"
	pb "github.com/evcorehq/ocppapi/data"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"
)

const (
	stationID = "CP001"
	// The transactions of the store: the first runs, the second has stopped.
	runningID, stoppedID = 1, 2
	// all is more than the transactions of the store.
	all = 10
	// received is the time of receipt of the status report.
	received = "2026-12-25T10:00:01Z"
)

var errBroken = errors.New("broken")

// message returns the message with the JSON payload.
//
//nolint:ireturn // P is a message type.
func message[P ocpp16j.Payload](t *testing.T, payload string) P {
	t.Helper()

	result, err := ocpp16j.DecodePayload[P]([]byte(payload))
	if err != nil {
		t.Fatal(err)
	}

	return result
}

// meterValues returns a MeterValues.req of one value of connector 1.
func meterValues(t *testing.T, field string) metervalues.Req {
	t.Helper()

	return message[metervalues.Req](t, `{"connectorId":1,`+field+
		`"meterValue":[{"timestamp":"2026-12-25T10:05:00Z",`+
		`"sampledValue":[{"value":"42"}]}]}`)
}

// chargePoint returns a Charge Point that has booted, and has reported the
// status and a meter value of connector 1.
func chargePoint(t *testing.T) chargepoint.ChargePoint {
	t.Helper()

	result, _, err := chargepoint.New(stationID).Boot(
		message[bootnotification.Req](t,
			`{"chargePointModel":"Model","chargePointVendor":"Vendor",`+
				`"firmwareVersion":"1.0","chargeBoxSerialNumber":"Box",`+
				`"chargePointSerialNumber":"Serial","iccid":"Iccid",`+
				`"imsi":"Imsi","meterSerialNumber":"Meter",`+
				`"meterType":"Type"}`),
		message[bootnotification.Conf](t,
			`{"currentTime":"2026-12-25T10:00:00Z","interval":300,`+
				`"status":"Accepted"}`),
	)
	if err != nil {
		t.Fatal(err)
	}

	receivedAt, err := time.Parse(time.RFC3339, received)
	if err != nil {
		t.Fatal(err)
	}

	result, _ = result.ReportStatus(message[statusnotification.Req](t,
		`{"connectorId":1,"errorCode":"NoError","status":"Charging"}`),
		receivedAt)
	result, _ = result.RecordMeterValues(meterValues(t, ""))

	return result
}

// started returns a transaction with one meter value.
func started(t *testing.T, transactionId int) transaction.Transaction {
	t.Helper()

	result, _ := transaction.Start(stationID,
		message[starttransaction.Req](t,
			`{"connectorId":1,"idTag":"TAG1","meterStart":10,`+
				`"timestamp":"2026-12-25T10:00:00Z"}`),
		message[starttransaction.Conf](t, fmt.Sprintf(
			`{"idTagInfo":{"status":"Accepted"},"transactionId":%d}`,
			transactionId)),
	)

	result, _, err := result.RecordMeterValues(meterValues(
		t, fmt.Sprintf(`"transactionId":%d,`, transactionId)))
	if err != nil {
		t.Fatal(err)
	}

	return result
}

// stopped returns the transaction after its stop, with transactionData.
func stopped(t *testing.T, transactionId int) transaction.Transaction {
	t.Helper()

	result, _, err := started(t, transactionId).Stop(
		message[stoptransaction.Req](t, fmt.Sprintf(
			`{"transactionId":%d,"meterStop":20,"idTag":"TAG1",`+
				`"timestamp":"2026-12-25T11:00:00Z","reason":"Local",`+
				`"transactionData":[{"timestamp":"2026-12-25T11:00:00Z",`+
				`"sampledValue":[{"value":"20"}]}]}`, transactionId)),
		message[stoptransaction.Conf](t, `{}`),
	)
	if err != nil {
		t.Fatal(err)
	}

	return result
}

// newSource returns a source on a store with one Charge Point and two
// transactions.
func newSource(t *testing.T) *data.Source {
	t.Helper()

	memory := memstore.New()

	err := errors.Join(
		memory.SaveChargePoint(t.Context(), chargePoint(t)),
		memory.SaveTransaction(t.Context(), started(t, runningID)),
		memory.SaveTransaction(t.Context(), stopped(t, stoppedID)),
	)
	if err != nil {
		t.Fatal(err)
	}

	return data.NewSource(memory)
}

// checkText compares a message with its text form.
func checkText[M proto.Message](t *testing.T, got, want M, text string) {
	t.Helper()

	err := prototext.Unmarshal([]byte(text), want)
	if err != nil {
		t.Fatal(err)
	}

	if !proto.Equal(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

func TestState(t *testing.T) {
	t.Parallel()

	got, err := newSource(t).State(t.Context(), "cp001")
	if err != nil {
		t.Fatal(err)
	}

	checkText(t, got, new(pb.GetStateResponse), `ocpp16 {
		station_id: "CP001"
		registration_status: REGISTRATION_STATUS_ACCEPTED
		boot_notification {
			charge_point_model: "Model"
			charge_point_vendor: "Vendor"
			firmware_version: "1.0"
			charge_box_serial_number: "Box"
			charge_point_serial_number: "Serial"
			iccid: "Iccid"
			imsi: "Imsi"
			meter_serial_number: "Meter"
			meter_type: "Type"
		}
		connectors {
			connector_id: 1
			status_notification {
				connector_id: 1
				error_code: CHARGE_POINT_ERROR_CODE_NO_ERROR
				status: CHARGE_POINT_STATUS_CHARGING
			}
			status_received_at { seconds: 1798192801 }
			meter_value {
				timestamp { seconds: 1798193100 }
				sampled_value { value: "42" }
			}
		}
	}`)
}

// A Charge Point that reported nothing yet has no boot and no connector.
func TestState_notBooted(t *testing.T) {
	t.Parallel()

	memory := memstore.New()

	err := memory.SaveChargePoint(t.Context(), chargepoint.New(stationID))
	if err != nil {
		t.Fatal(err)
	}

	got, err := data.NewSource(memory).State(t.Context(), stationID)
	if err != nil {
		t.Fatal(err)
	}

	checkText(t, got, new(pb.GetStateResponse),
		`ocpp16 { station_id: "CP001" }`)
}

func TestTransaction(t *testing.T) {
	t.Parallel()

	got, err := newSource(t).Transaction(t.Context(), stationID, "2")
	if err != nil {
		t.Fatal(err)
	}

	checkText(t, got, new(pb.Transaction), `ocpp16 {
		transaction_id: 2
		start_transaction {
			connector_id: 1
			id_tag: "TAG1"
			meter_start: 10
			timestamp { seconds: 1798192800 }
			transaction_id: 2
			id_tag_info { status: AUTHORIZATION_STATUS_ACCEPTED }
		}
		stop_transaction {
			id_tag: "TAG1"
			meter_stop: 20
			timestamp { seconds: 1798196400 }
			reason: REASON_LOCAL
			transaction_data {
				timestamp { seconds: 1798196400 }
				sampled_value { value: "20" }
			}
		}
		meter_value {
			timestamp { seconds: 1798193100 }
			sampled_value { value: "42" }
		}
	}`)
}

// The newest transactions come first, without their meter values.
func TestTransactions(t *testing.T) {
	t.Parallel()

	source := newSource(t)

	for before, want := range map[string]string{
		"": `transactions { ocpp16 {
			transaction_id: 2
			start_transaction {
				connector_id: 1
				id_tag: "TAG1"
				meter_start: 10
				timestamp { seconds: 1798192800 }
				transaction_id: 2
				id_tag_info { status: AUTHORIZATION_STATUS_ACCEPTED }
			}
			stop_transaction {
				id_tag: "TAG1"
				meter_stop: 20
				timestamp { seconds: 1798196400 }
				reason: REASON_LOCAL
			}
		} }`,
		"2": `transactions { ocpp16 {
			transaction_id: 1
			start_transaction {
				connector_id: 1
				id_tag: "TAG1"
				meter_start: 10
				timestamp { seconds: 1798192800 }
				transaction_id: 1
				id_tag_info { status: AUTHORIZATION_STATUS_ACCEPTED }
			}
		} }`,
		"1": "",
	} {
		const oneTransaction = 1

		got, err := source.Transactions(
			t.Context(), stationID, before, oneTransaction,
		)
		if err != nil {
			t.Fatal(err)
		}

		checkText(t,
			&pb.ListTransactionsResponse{Transactions: got, NextPageToken: ""},
			new(pb.ListTransactionsResponse), want)
	}
}

// ask calls one method of a Source.
type ask func(ctx context.Context, source *data.Source) error

func state(id string) ask {
	return func(ctx context.Context, source *data.Source) error {
		_, err := source.State(ctx, id)

		return err //nolint:wrapcheck // the test checks the error
	}
}

func oneTransaction(id string) ask {
	return func(ctx context.Context, source *data.Source) error {
		_, err := source.Transaction(ctx, stationID, id)

		return err //nolint:wrapcheck // the test checks the error
	}
}

func transactions(before string) ask {
	return func(ctx context.Context, source *data.Source) error {
		_, err := source.Transactions(ctx, stationID, before, all)

		return err //nolint:wrapcheck // the test checks the error
	}
}

func TestSource_notFound(t *testing.T) {
	t.Parallel()

	source := newSource(t)

	for name, ask := range map[string]ask{
		"Charge Point":       state("CP002"),
		"transaction":        oneTransaction("99"),
		"negative id":        oneTransaction("-99"),
		"text":               oneTransaction("x"),
		"too large":          oneTransaction("4294967297"),
		"another text for 2": oneTransaction("02"),
		"before a text":      transactions("x"),
	} {
		err := ask(t.Context(), source)
		if !errors.Is(err, shared.ErrNotFound) {
			t.Errorf("%s: got %v, want ErrNotFound", name, err)
		}
	}
}

// brokenReader is a store that is away.
type brokenReader struct{}

func (brokenReader) ChargePoint(
	context.Context, chargepoint.Identity,
) (chargepoint.ChargePoint, error) {
	return chargepoint.ChargePoint{}, errBroken
}

func (brokenReader) Transaction(
	context.Context, chargepoint.Identity, types.Integer,
) (transaction.Transaction, error) {
	return transaction.Transaction{}, errBroken
}

func (brokenReader) Transactions(
	context.Context, chargepoint.Identity, *types.Integer, int,
) ([]transaction.Transaction, error) {
	return nil, errBroken
}

func TestSource_readerFails(t *testing.T) {
	t.Parallel()

	source := data.NewSource(brokenReader{})

	for name, ask := range map[string]ask{
		"state":        state(stationID),
		"transaction":  oneTransaction("1"),
		"transactions": transactions(""),
	} {
		err := ask(t.Context(), source)
		if !errors.Is(err, errBroken) || errors.Is(err, shared.ErrNotFound) {
			t.Errorf("%s: got %v, want the error of the store", name, err)
		}
	}
}
