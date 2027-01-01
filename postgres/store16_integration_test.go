//go:build !unit && !functional

package postgres_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/ocpp/postgres"
	"github.com/evcorehq/ocpp16/chargepoint"
	"github.com/evcorehq/ocpp16/dispatch"
	"github.com/evcorehq/ocpp16/store"
	"github.com/evcorehq/ocpp16/transaction"
	"github.com/evcorehq/ocpp16j"
	"github.com/evcorehq/ocpp16messages/bootnotification"
	"github.com/evcorehq/ocpp16messages/metervalues"
	"github.com/evcorehq/ocpp16messages/starttransaction"
	"github.com/evcorehq/ocpp16messages/statusnotification"
	"github.com/evcorehq/ocpp16messages/stoptransaction"
	types "github.com/evcorehq/ocpp16types"
	"github.com/evcorehq/testkit/testdb"
)

// Payloads of OCPP 1.6 chapter 6.
const (
	bootReq = `{"chargePointVendor":"VendorX","chargePointModel":"ModelY",` +
		`"firmwareVersion":"1.0"}`
	bootConf = `{"status":"Accepted","currentTime":"2026-12-21T10:00:00Z",` +
		`"interval":300}`
	statusCharger = `{"connectorId":0,"errorCode":"NoError",` +
		`"status":"Available"}`
	statusPreparing = `{"connectorId":1,"errorCode":"NoError",` +
		`"status":"Preparing","timestamp":"2026-12-21T10:00:00.123456789Z"}`
	statusCharging = `{"connectorId":1,"errorCode":"NoError",` +
		`"status":"Charging","timestamp":"2026-12-21T10:01:00Z"}`
	clockValues = `{"connectorId":2,"meterValue":[` +
		`{"timestamp":"2026-12-21T10:00:00Z","sampledValue":[` +
		`{"value":"20.5","measurand":"Temperature","unit":"Celsius"}]}]}`

	startReq = `{"connectorId":1,"idTag":"TAG1","meterStart":100,` +
		`"timestamp":"2026-12-21T10:01:00Z","reservationId":7}`
	startConf = `{"transactionId":1,"idTagInfo":{"status":"Accepted",` +
		`"parentIdTag":"PARENT"}}`
	firstValues = `{"connectorId":1,"transactionId":1,"meterValue":[` +
		`{"timestamp":"2026-12-21T10:02:00Z",` +
		`"sampledValue":[{"value":"110"}]},` +
		`{"timestamp":"2026-12-21T10:03:00Z",` +
		`"sampledValue":[{"value":"120"}]}]}`
	lateValues = `{"connectorId":1,"transactionId":1,"meterValue":[` +
		`{"timestamp":"2026-12-21T10:02:30Z",` +
		`"sampledValue":[{"value":"115"}]}]}`
	stopReq = `{"transactionId":1,"meterStop":130,` +
		`"timestamp":"2026-12-21T10:04:00Z","reason":"Local"}`
)

// The transactionIds of the sequence. The last one is the highest integer
// of OCPP 1.6.
const (
	firstTransactionId = 1
	nextTransactionId  = 2
	maxTransactionId   = 2147483647
)

// message returns the OCPP 1.6 message of a payload.
//
//nolint:ireturn // P is a message type.
func message[P ocpp16j.Payload](t *testing.T, payload string) P {
	t.Helper()

	decoded, err := ocpp16j.DecodePayload[P](json.RawMessage(payload))
	check(t, err)

	return decoded
}

func integer(t *testing.T, value int) types.Integer {
	t.Helper()

	result, err := types.NewInteger(value)
	check(t, err)

	return result
}

// received is the time the core received a message, in the location that
// PostgreSQL gives it back in.
func received(t *testing.T) time.Time {
	t.Helper()

	at, err := time.Parse(time.RFC3339, "2026-12-21T10:05:00Z")
	check(t, err)

	return at.Local() //nolint:gosmopolitan // the location of the driver
}

// wantChargePoint fails the test unless the store gives want for name.
func wantChargePoint(
	t *testing.T,
	charge store.ChargePoints,
	name chargepoint.Identity,
	want chargepoint.ChargePoint,
) {
	t.Helper()

	got, err := charge.ChargePoint(t.Context(), name)
	check(t, err)

	if !reflect.DeepEqual(got, want) {
		t.Errorf("ChargePoint(%q) = %+v, want %+v", name, got, want)
	}
}

// Each save and load gives the same aggregate back, also before the first
// BootNotification, and for the identity in another case.
func TestStore16_ChargePoint(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	charge := postgres.NewStore16(testdb.Pool(t), operator.DefaultID)

	_, err := charge.ChargePoint(ctx, identity)
	wantError(t, err, store.ErrNotFound)

	want, _ := chargepoint.New(identity).ReportStatus(
		message[statusnotification.Req](t, statusCharger), received(t),
	)
	check(t, charge.SaveChargePoint(ctx, want))
	wantChargePoint(t, charge, identity, want)

	want, _, err = want.Boot(
		message[bootnotification.Req](t, bootReq),
		message[bootnotification.Conf](t, bootConf),
	)
	check(t, err)

	want, _ = want.ReportStatus(
		message[statusnotification.Req](t, statusPreparing), received(t),
	)
	want, _ = want.RecordMeterValues(
		message[metervalues.Req](t, clockValues),
	)
	check(t, charge.SaveChargePoint(ctx, want))
	wantChargePoint(t, charge, identityLower, want)

	want, _ = want.ReportStatus(
		message[statusnotification.Req](t, statusCharging), received(t),
	)
	check(t, charge.SaveChargePoint(ctx, want))
	wantChargePoint(t, charge, identity, want)

	_, err = charge.ChargePoint(ctx, otherStation)
	wantError(t, err, store.ErrNotFound)
}

// wantTransaction fails the test unless the store gives want back.
func wantTransaction(
	t *testing.T,
	charge store.Transactions,
	want transaction.Transaction,
) {
	t.Helper()

	got, err := charge.Transaction(
		t.Context(), identityLower, want.TransactionId(),
	)
	check(t, err)

	if !reflect.DeepEqual(got, want) {
		t.Errorf("Transaction = %+v, want %+v", got, want)
	}
}

// A transaction keeps its messages from the start to a meter value that
// arrives after the stop (OCPP 1.6 section 3.7.1).
func TestStore16_Transaction(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	charge := postgres.NewStore16(testdb.Pool(t), operator.DefaultID)

	want, _ := transaction.Start(
		identity,
		message[starttransaction.Req](t, startReq),
		message[starttransaction.Conf](t, startConf),
	)

	_, err := charge.Transaction(ctx, identity, want.TransactionId())
	wantError(t, err, store.ErrNotFound)

	check(t, charge.SaveTransaction(ctx, want))
	wantTransaction(t, charge, want)

	want, _, err = want.RecordMeterValues(
		message[metervalues.Req](t, firstValues),
	)
	check(t, err)
	check(t, charge.SaveTransaction(ctx, want))
	wantTransaction(t, charge, want)

	running := want

	want, _, err = want.Stop(
		message[stoptransaction.Req](t, stopReq),
		message[stoptransaction.Conf](t, `{}`),
	)
	check(t, err)
	check(t, charge.SaveTransaction(ctx, want))

	// A late save of the running transaction, from a core that lost the
	// station, does not take the stop away.
	check(t, charge.SaveTransaction(ctx, running))
	wantTransaction(t, charge, want)

	want, _, err = want.RecordMeterValues(
		message[metervalues.Req](t, lateValues),
	)
	check(t, err)
	check(t, charge.SaveTransaction(ctx, want))
	wantTransaction(t, charge, want)

	// The transactionId is right, and the Charge Point is another one.
	_, err = charge.Transaction(ctx, otherStation, want.TransactionId())
	wantError(t, err, store.ErrNotFound)
}

// A Charge Point sends a message again on a new connection when it got no
// answer on the old one (section 3.7.1). The store holds it once.
func TestStore16_repeatedMeterValues(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	charge := postgres.NewStore16(testdb.Pool(t), operator.DefaultID)
	dispatcher := dispatch.New(dispatch.Config{
		Store: charge, Decider: nil, Now: nil, ReceivedAt: received(t),
	})

	want, _ := transaction.Start(
		identity,
		message[starttransaction.Req](t, startReq),
		message[starttransaction.Conf](t, startConf),
	)
	check(t, charge.SaveTransaction(ctx, want))

	want, _, err := want.RecordMeterValues(
		message[metervalues.Req](t, lateValues),
	)
	check(t, err)

	for _, messageId := range []string{"first", "second"} {
		uniqueId, err := ocpp16j.NewUniqueId(messageId)
		check(t, err)

		call, err := ocpp16j.NewCall(
			uniqueId, ocpp16j.ActionMeterValues, json.RawMessage(lateValues),
		)
		check(t, err)

		_, err = dispatcher.HandleCall(
			postgres.WithMessage(ctx, connectionOne, messageId), identity, call,
		)
		check(t, err)
	}

	wantTransaction(t, charge, want)
}

// Transactions gives the highest transactionId first, by number and not by
// text, and without the rows of another version or Charge Point.
func TestStore16_Transactions(t *testing.T) {
	t.Parallel()

	const (
		lowId    = 2
		middleId = 9
		highId   = 10
		pageSize = 2
	)

	ctx := t.Context()
	database := testdb.Pool(t)
	charge := postgres.NewStore16(database, operator.DefaultID)

	for _, id := range []int{lowId, middleId, highId} {
		saved, _ := transaction.Start(
			identity,
			message[starttransaction.Req](t, startReq),
			message[starttransaction.Conf](t, fmt.Sprintf(
				`{"transactionId":%d,"idTagInfo":{"status":"Accepted"}}`, id,
			)),
		)
		check(t, charge.SaveTransaction(ctx, saved))
	}

	_, err := database.ExecContext(ctx, `INSERT INTO transaction (
    operator_id, identity_key, identity, subprotocol, transaction_id,
    start_request, start_response, stop_request
)
SELECT operator_id, identity_key, identity, 'ocpp2.0.1', 'AB-12',
    start_request, start_response, stop_request
FROM transaction WHERE transaction_id = '2'`)
	check(t, err)

	wantPage := func(
		station chargepoint.Identity, before *types.Integer, want ...int,
	) {
		t.Helper()

		found, err := charge.Transactions(ctx, station, before, pageSize)
		check(t, err)

		got := make([]int, len(found))

		for index, one := range found {
			got[index] = int(one.TransactionId().Value())
		}

		if !slices.Equal(got, want) {
			t.Errorf("Transactions = %v, want %v", got, want)
		}
	}

	last := integer(t, middleId)

	wantPage(identityLower, nil, highId, middleId)
	wantPage(identity, &last, lowId)
	wantPage(otherStation, nil)
}

// The ids are positive and never given twice, and end with the highest
// OCPP 1.6 integer.
func TestStore16_NextTransactionId(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	database := testdb.Pool(t)
	charge := postgres.NewStore16(database, operator.DefaultID)

	for _, want := range []int{firstTransactionId, nextTransactionId} {
		got, err := charge.NextTransactionId(ctx)
		check(t, err)

		if got != integer(t, want) {
			t.Errorf("NextTransactionId = %v, want %d", got, want)
		}
	}

	_, err := database.ExecContext(
		ctx, "SELECT setval('transaction_id_seq', $1)", maxTransactionId,
	)
	check(t, err)

	_, err = charge.NextTransactionId(ctx)
	wantFault(t, err)
}

// A row that holds no OCPP 1.6 message is a fault, never a wrong aggregate.
func TestStore16_RefusesBrokenRows(t *testing.T) {
	t.Parallel()

	for _, statement := range []string{
		`UPDATE station_state SET boot_request = '{"unknown":1}'`,
		`UPDATE station_state SET registration_status = 'Unknown'`,
		`UPDATE connector_status SET request = '{"unknown":1}'`,
		`UPDATE connector_meter_value SET request = '{"unknown":1}'`,
	} {
		t.Run(statement, func(t *testing.T) {
			t.Parallel()

			database := testdb.Pool(t)
			charge := postgres.NewStore16(database, operator.DefaultID)

			saved, _, err := chargepoint.New(identity).Boot(
				message[bootnotification.Req](t, bootReq),
				message[bootnotification.Conf](t, bootConf),
			)
			check(t, err)

			saved, _ = saved.ReportStatus(
				message[statusnotification.Req](t, statusCharger), received(t),
			)
			saved, _ = saved.RecordMeterValues(
				message[metervalues.Req](t, clockValues),
			)
			check(t, charge.SaveChargePoint(t.Context(), saved))

			_, err = database.ExecContext(t.Context(), statement)
			check(t, err)

			_, err = charge.ChargePoint(t.Context(), identity)
			wantFault(t, err)
		})
	}
}

func TestStore16_RefusesBrokenTransactions(t *testing.T) {
	t.Parallel()

	for _, statement := range []string{
		`UPDATE transaction SET start_request = '{"unknown":1}'`,
		`UPDATE transaction SET start_response = '{"unknown":1}'`,
		`UPDATE transaction SET stop_request = '{"unknown":1}'`,
		`UPDATE transaction SET stop_request = '{"transactionId":2,` +
			`"meterStop":130,"timestamp":"2026-12-21T10:04:00Z"}'`,
		`UPDATE transaction_meter_value SET request = '{"unknown":1}'`,
		`UPDATE transaction_meter_value SET request = '` + clockValues + `'`,
	} {
		t.Run(statement, func(t *testing.T) {
			t.Parallel()

			database := testdb.Pool(t)
			charge := postgres.NewStore16(database, operator.DefaultID)

			saved, _ := transaction.Start(
				identity,
				message[starttransaction.Req](t, startReq),
				message[starttransaction.Conf](t, startConf),
			)

			saved, _, err := saved.RecordMeterValues(
				message[metervalues.Req](t, firstValues),
			)
			check(t, err)
			check(t, charge.SaveTransaction(t.Context(), saved))

			_, err = database.ExecContext(t.Context(), statement)
			check(t, err)

			_, err = charge.Transaction(
				t.Context(), identity, saved.TransactionId(),
			)
			wantFault(t, err)
		})
	}
}

func TestStore16_ClosedDatabase(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	charge := postgres.NewStore16(closedDatabase(t), operator.DefaultID)

	_, err := charge.ChargePoint(ctx, identity)
	wantFault(t, err)

	wantFault(t, charge.SaveChargePoint(ctx, chargepoint.New(identity)))

	_, err = charge.NextTransactionId(ctx)
	wantFault(t, err)

	started, _ := transaction.Start(
		identity,
		message[starttransaction.Req](t, startReq),
		message[starttransaction.Conf](t, startConf),
	)
	wantFault(t, charge.SaveTransaction(ctx, started))

	_, err = charge.Transaction(ctx, identity, started.TransactionId())
	wantFault(t, err)

	_, err = charge.Transactions(ctx, identity, nil, firstTransactionId)
	wantFault(t, err)
}

// A pending Charge Point may still send the messages that the Central System
// asked for, after another instance loads it (OCPP 1.6, section 4.2).
func TestStore16_Triggered(t *testing.T) {
	t.Parallel()

	charge := postgres.NewStore16(testdb.Pool(t), operator.DefaultID)

	pending, _, err := chargepoint.New(identity).Boot(
		message[bootnotification.Req](t, bootReq),
		message[bootnotification.Conf](t, strings.Replace(
			bootConf, "Accepted", "Pending", oneRow,
		)),
	)
	check(t, err)

	want, _ := pending.Trigger(chargepoint.Instruction{
		MessageId: askedID, Message: chargepoint.Message{
			Action:      ocpp16j.ActionStatusNotification,
			ConnectorId: new(firstEvse),
		},
		Once: true, Accepted: false, Done: nil,
	}).Trigger(chargepoint.Instruction{
		MessageId: otherID, Message: chargepoint.Message{
			Action: ocpp16j.ActionMeterValues, ConnectorId: nil,
		},
		Once: false, Accepted: false, Done: []int32{firstEvse},
	}).Accept(otherID)
	check(t, charge.SaveChargePoint(t.Context(), want))
	wantChargePoint(t, charge, identity, want)
}

// A trigger can go out before the first BootNotification.
func TestStore16_TriggeredWithoutBoot(t *testing.T) {
	t.Parallel()

	charge := postgres.NewStore16(testdb.Pool(t), operator.DefaultID)

	want := chargepoint.New(identity).Trigger(chargepoint.Instruction{
		MessageId: askedID, Message: chargepoint.Message{
			Action: ocpp16j.ActionHeartbeat, ConnectorId: nil,
		},
		Once: true, Accepted: false, Done: nil,
	})
	check(t, charge.SaveChargePoint(t.Context(), want))
	wantChargePoint(t, charge, identity, want)
}

// The engine applies a message again when it could not save the session. The
// transaction gets its meter values once.
func TestStore16_MeterValuesTwice(t *testing.T) {
	t.Parallel()

	charge := postgres.NewStore16(testdb.Pool(t), operator.DefaultID)

	started, _ := transaction.Start(identity,
		message[starttransaction.Req](t, startReq),
		message[starttransaction.Conf](t, startConf),
	)
	check(t, charge.SaveTransaction(t.Context(), started))

	for _, messageID := range []string{"m1", "m1", "m2"} {
		found, err := charge.Transaction(
			t.Context(), identity, started.TransactionId(),
		)
		check(t, err)

		recorded, event, err := found.RecordMeterValues(
			message[metervalues.Req](t, lateValues),
		)
		check(t, err)
		check(t, charge.SaveTransaction(
			postgres.WithMessage(t.Context(), connectionOne, messageID),
			recorded, record(t, event),
		))
	}

	const messages = 2

	got, err := charge.Transaction(
		t.Context(), identity, started.TransactionId(),
	)
	check(t, err)

	if values := got.MeterValues(); len(values) != messages {
		t.Errorf("%d meter values, want %d", len(values), messages)
	}
}

// PostgreSQL refuses the character U+0000. No station has it in its identity.
func TestStore16_NulIdentity(t *testing.T) {
	t.Parallel()

	const refused = "CS\x001"

	charge := postgres.NewStore16(testdb.Pool(t), operator.DefaultID)

	_, err := charge.ChargePoint(t.Context(), refused)
	wantError(t, err, store.ErrNotFound)

	_, err = charge.Transaction(
		t.Context(), refused, integer(t, firstTransactionId),
	)
	wantError(t, err, store.ErrNotFound)

	found, err := charge.Transactions(t.Context(), refused, nil, all)
	if err != nil || found != nil {
		t.Errorf("Transactions = %v, %v, want none", found, err)
	}
}

// A station sends meter values for hours. Loading the transaction takes memory
// in proportion to their number, and does not copy them again for each one.
//
//nolint:paralleltest // The memory of other tests would count too.
func TestStore16_ManyMeterValues(t *testing.T) {
	const (
		few    = 2000
		factor = 4
		// limit is far below factor squared.
		limit = 2 * factor
	)

	database := testdb.Pool(t)
	kept := postgres.NewStore16(database, operator.DefaultID)
	started, _ := transaction.Start(identity,
		message[starttransaction.Req](t, startReq),
		message[starttransaction.Conf](t, startConf),
	)
	check(t, kept.SaveTransaction(t.Context(), started))

	load := func(stored int) uint64 {
		_, err := database.ExecContext(t.Context(), `
			INSERT INTO transaction_meter_value
			(operator_id, identity_key, subprotocol, transaction_id, position,
			request)
			SELECT $1, lower($2), 'ocpp1.6', $3, position, '{"connectorId":1,
			"transactionId":1,"meterValue":[{
			"timestamp":"2026-12-25T06:00:00Z",
			"sampledValue":[{"value":"1"}]}]}'
			FROM generate_series(0, $4::int - 1) AS position
			ON CONFLICT DO NOTHING`,
			operator.DefaultID, identity, started.TransactionId().String(),
			stored,
		)
		check(t, err)

		var before, after runtime.MemStats

		runtime.ReadMemStats(&before)

		loaded, err := kept.Transaction(
			t.Context(), identity, started.TransactionId(),
		)
		check(t, err)
		runtime.ReadMemStats(&after)

		if got := len(loaded.MeterValues()); got != stored {
			t.Errorf("%d meter values, want %d", got, stored)
		}

		return after.TotalAlloc - before.TotalAlloc
	}

	one, more := load(few), load(few*factor)
	if more > one*limit {
		t.Errorf("%d values take %d bytes, and %d take %d",
			few, one, few*factor, more)
	}
}
