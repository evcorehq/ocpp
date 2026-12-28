//go:build !unit && !integration

package data_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/evcorehq/ocpp/grpc16/data"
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
	pb "github.com/evcorehq/ocppapi/ocpp16/data"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"
)

const (
	stationId = "CP001"
	// The transactions of the store: the first runs, the second has stopped.
	runningId, stoppedId = 1, 2
	// unknownId is no transaction of the store.
	unknownId = 99
	// defaultSize asks for a page of the size that the API gives.
	defaultSize = 0
	// received is the time of receipt of the status report.
	received = "2026-12-25T10:00:01Z"
	statusOf = "GetTransaction(%d) = %v, want %v"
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

	result, _, err := chargepoint.New(stationId).Boot(
		message[bootnotification.Req](t,
			`{"chargePointModel":"Model","chargePointVendor":"Vendor",`+
				`"firmwareVersion":"1.0"}`),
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

	result, _ := transaction.Start(stationId,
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

// newServer returns a server on a store with one Charge Point and two
// transactions.
func newServer(t *testing.T) *data.Server {
	t.Helper()

	memory := memstore.New()

	err := errors.Join(
		memory.SaveChargePoint(t.Context(), chargePoint(t)),
		memory.SaveTransaction(t.Context(), started(t, runningId)),
		memory.SaveTransaction(t.Context(), stopped(t, stoppedId)),
	)
	if err != nil {
		t.Fatal(err)
	}

	return data.NewServer(memory)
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

func TestGetChargePoint(t *testing.T) {
	t.Parallel()

	got, err := newServer(t).GetChargePoint(t.Context(),
		&pb.GetChargePointRequest{StationId: "cp001"})
	if err != nil {
		t.Fatal(err)
	}

	checkText(t, got, new(pb.GetChargePointResponse), `charge_point {
		station_id: "CP001"
		registration_status: REGISTRATION_STATUS_ACCEPTED
		boot_notification {
			charge_point_model: "Model"
			charge_point_vendor: "Vendor"
			firmware_version: "1.0"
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
func TestGetChargePoint_NotBooted(t *testing.T) {
	t.Parallel()

	memory := memstore.New()

	err := memory.SaveChargePoint(t.Context(), chargepoint.New(stationId))
	if err != nil {
		t.Fatal(err)
	}

	got, err := data.NewServer(memory).GetChargePoint(t.Context(),
		&pb.GetChargePointRequest{StationId: stationId})
	if err != nil {
		t.Fatal(err)
	}

	checkText(t, got, new(pb.GetChargePointResponse),
		`charge_point { station_id: "CP001" }`)
}

func TestGetTransaction(t *testing.T) {
	t.Parallel()

	got, err := newServer(t).GetTransaction(t.Context(),
		&pb.GetTransactionRequest{
			StationId: stationId, TransactionId: stoppedId,
		})
	if err != nil {
		t.Fatal(err)
	}

	checkText(t, got, new(pb.GetTransactionResponse), `transaction {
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

// listOne returns the page with one transaction that the token names.
func listOne(
	t *testing.T, server *data.Server, token string,
) *pb.ListTransactionsResponse {
	t.Helper()

	const oneTransaction = 1

	page, err := server.ListTransactions(t.Context(),
		&pb.ListTransactionsRequest{
			StationId: stationId, PageSize: oneTransaction, PageToken: token,
		})
	if err != nil {
		t.Fatal(err)
	}

	return page
}

// A page has the newest transactions first, without their meter values, and
// the token of the next page.
func TestListTransactions(t *testing.T) {
	t.Parallel()

	server := newServer(t)
	first := listOne(t, server, "")
	second := listOne(t, server, first.GetNextPageToken())

	checkText(t, first, new(pb.ListTransactionsResponse), `
		transactions {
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
		}
		next_page_token: "2"`)
	checkText(t, second, new(pb.ListTransactionsResponse), `
		transactions {
			transaction_id: 1
			start_transaction {
				connector_id: 1
				id_tag: "TAG1"
				meter_start: 10
				timestamp { seconds: 1798192800 }
				transaction_id: 1
				id_tag_info { status: AUTHORIZATION_STATUS_ACCEPTED }
			}
		}`)
}

// A Charge Point without a transaction has one empty page.
func TestListTransactions_None(t *testing.T) {
	t.Parallel()

	page, err := newServer(t).ListTransactions(t.Context(),
		&pb.ListTransactionsRequest{
			StationId: "CP002", PageSize: defaultSize, PageToken: "",
		})
	if err != nil {
		t.Fatal(err)
	}

	checkText(t, page, new(pb.ListTransactionsResponse), "")
}

func TestListTransactions_InvalidArgument(t *testing.T) {
	t.Parallel()

	const tooMany, negative = 1001, -1

	for _, request := range []*pb.ListTransactionsRequest{
		{StationId: "", PageSize: defaultSize, PageToken: ""},
		{StationId: stationId, PageSize: negative, PageToken: ""},
		{StationId: stationId, PageSize: tooMany, PageToken: ""},
		{StationId: stationId, PageSize: defaultSize, PageToken: "x"},
	} {
		_, err := newServer(t).ListTransactions(t.Context(), request)
		if status.Code(err) != codes.InvalidArgument {
			t.Errorf("%v: error = %v", request, err)
		}
	}
}

func TestGet_Errors(t *testing.T) {
	t.Parallel()

	server := newServer(t)

	_, err := server.GetChargePoint(t.Context(),
		&pb.GetChargePointRequest{StationId: "CP002"})
	if status.Code(err) != codes.NotFound {
		t.Errorf("GetChargePoint: error = %v", err)
	}

	_, err = server.GetChargePoint(t.Context(),
		&pb.GetChargePointRequest{StationId: ""})
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("GetChargePoint: error = %v", err)
	}

	for transactionId, want := range map[int32]codes.Code{
		unknownId: codes.NotFound, -unknownId: codes.NotFound,
	} {
		_, err := server.GetTransaction(
			t.Context(),
			&pb.GetTransactionRequest{
				StationId:     stationId,
				TransactionId: transactionId,
			},
		)
		if status.Code(err) != want {
			t.Errorf(statusOf, transactionId, err, want)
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

// A fault of the store is Internal, as in the Administration API.
func TestInternal(t *testing.T) {
	t.Parallel()

	server := data.NewServer(brokenReader{})

	_, chargePointErr := server.GetChargePoint(t.Context(),
		&pb.GetChargePointRequest{StationId: stationId})
	_, transactionErr := server.GetTransaction(t.Context(),
		&pb.GetTransactionRequest{
			StationId: stationId, TransactionId: runningId,
		})
	_, listErr := server.ListTransactions(t.Context(),
		&pb.ListTransactionsRequest{
			StationId: stationId, PageSize: defaultSize, PageToken: "",
		})

	for _, err := range []error{chargePointErr, transactionErr, listErr} {
		if status.Code(err) != codes.Internal {
			t.Errorf("error = %v, want Internal", err)
		}
	}
}
