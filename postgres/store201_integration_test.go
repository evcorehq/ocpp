//go:build !unit && !functional

package postgres_test

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/evcorehq/ocpp/grpc201/data"
	"github.com/evcorehq/ocpp/grpcapi/events"
	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/ocpp/postgres"
	"github.com/evcorehq/ocpp201/chargingstation"
	domain "github.com/evcorehq/ocpp201/events"
	"github.com/evcorehq/ocpp201/memstore"
	"github.com/evcorehq/ocpp201/store"
	"github.com/evcorehq/ocpp201j"
	"github.com/evcorehq/ocpp201messages/bootnotification"
	"github.com/evcorehq/ocpp201messages/metervalues"
	"github.com/evcorehq/ocpp201messages/notifyreport"
	"github.com/evcorehq/ocpp201messages/statusnotification"
	"github.com/evcorehq/ocpp201messages/transactionevent"
	types "github.com/evcorehq/ocpp201types"
	"github.com/evcorehq/ocppcore/engine"
	"github.com/evcorehq/testkit/testdb"
)

// Payloads of OCPP 2.0.1 Part 2.
const (
	bootRequest201 = `{"reason":"PowerUp","chargingStation":{"model":"M1",` +
		`"vendorName":"V1","serialNumber":"secret","modem":{"iccid":"1"}},` +
		`"customData":{"vendorId":"org.example","note":"secret"}}`
	statusRequest201 = `{"timestamp":"2026-12-25T10:00:00.5Z",` +
		`"connectorStatus":%q,"evseId":%d,"connectorId":1}`
	valuesRequest201 = `{"evseId":%d,"meterValue":[{"timestamp":` +
		`"2026-12-25T10:00:00Z","sampledValue":[{"value":20.50}]}]}`
	reportRequest201 = `{"requestId":1,"seqNo":0,` +
		`"generatedAt":"2026-12-25T10:00:00Z","reportData":[%s]}`
	variable201 = `{"component":{"name":%q},"variable":{"name":%q},` +
		`"variableAttribute":[{"value":%q}]}`
	described201 = `{"component":{"name":"EVSE","evse":{"id":1}},` +
		`"variable":{"name":"AvailabilityState"},` +
		`"variableAttribute":[{"value":"a\u0000b"}]`
	characteristics201 = `,"variableCharacteristics":` +
		`{"dataType":"OptionList","supportsMonitoring":true,` +
		`"valuesList":"Available,\u0000,Occupied"}`
	event201 = `{"eventType":%q,"seqNo":%d,` +
		`"timestamp":"2026-12-25T10:00:00Z","triggerReason":"Trigger",` +
		`"transactionInfo":{"transactionId":%q},` +
		`"idToken":{"idToken":"DRIVER-7","type":"Central"}}`
)

// all is a page size above the number of rows of each test.
const all = 100

// store201 is a store of the OCPP 2.0.1 engine with its reader.
type store201 interface {
	store.Store
	data.Reader
}

// request201 returns the OCPP 2.0.1 request of a payload.
//
//nolint:ireturn // Q is a message type.
func request201[Q ocpp201j.RequestPayload](
	t *testing.T,
	payload string,
	values ...any,
) Q {
	t.Helper()

	decoded, err := ocpp201j.DecodeRequest[Q](
		json.RawMessage(fmt.Sprintf(payload, values...)),
	)
	check(t, err)

	return decoded
}

func identity201(
	t *testing.T,
	name string,
) ocpp201j.ChargingStationIdentity {
	t.Helper()

	made, err := ocpp201j.NewChargingStationIdentity(name)
	check(t, err)

	return made
}

func transactionId201(t *testing.T, name string) types.IdentifierString36 {
	t.Helper()

	made, err := types.NewIdentifierString36(name)
	check(t, err)

	return made
}

// station201 returns a Charging Station with every kind of state.
func station201(t *testing.T) chargingstation.ChargingStation {
	t.Helper()

	station, err := chargingstation.New(identity201(t, identity)).Boot(
		request201[bootnotification.Request](t, bootRequest201),
		types.RegistrationStatusEnumTypePending,
	)
	check(t, err)

	for evseId, status := range []string{"Unavailable", "Occupied", "Faulted"} {
		station = station.ReportStatus(
			request201[statusnotification.Request](
				t, statusRequest201, status, evseId,
			), received(t),
		).RecordMeterValues(
			request201[metervalues.Request](t, valuesRequest201, evseId),
		)
	}

	station, _ = station.Trigger(chargingstation.Instruction{
		MessageId: askedID, Message: chargingstation.Message{
			Action: ocpp201j.ActionNotifyReport, RequestId: new(reportID),
			EvseId: nil, ConnectorId: nil, CertificateType: "",
			TransactionId: nil, SeqNo: nil,
		},
		Once: false, Accepted: false, Done: nil, Events: nil,
	}).Trigger(chargingstation.Instruction{
		MessageId: otherID, Message: chargingstation.Message{
			Action: ocpp201j.ActionStatusNotification, RequestId: nil,
			EvseId: new(firstEvse), ConnectorId: new(secondEvse),
			CertificateType: "V2GCertificate", TransactionId: new(otherID),
			SeqNo: new(reportID),
		},
		Once: true, Accepted: false, Done: []int32{secondEvse},
		Events: []chargingstation.Event{{
			Number: int(reportID), TransactionId: otherID,
			EvseId: new(firstEvse), SeqNo: new(reportID),
		}},
	}).Accept(otherID)

	return station
}

// fill201 saves the same state in any store: a Charging Station, a device
// model whose variables come twice, and three transactions whose events come
// in any order.
// The event types and the transaction of the tests.
const (
	started201     = "Started"
	updated201     = "Updated"
	endedType      = "Ended"
	transaction201 = "T1"
)

func fill201(t *testing.T, target store.Store) {
	t.Helper()

	ctx, station := t.Context(), station201(t)

	check(t, target.SaveChargingStation(
		ctx, chargingstation.New(station.Identity()),
	))
	check(t, target.SaveChargingStation(ctx, station))

	for _, value := range []string{"1", "2"} {
		request := request201[notifyreport.Request](t, reportRequest201,
			strings.Join([]string{
				fmt.Sprintf(variable201, "SecurityCtrlr", "Identity", value),
				fmt.Sprintf(variable201, "Clock", "TimeSource", value),
				fmt.Sprintf(variable201, "CLOCK", "TimeSource", value+"x"),
				strings.ReplaceAll(
					fmt.Sprintf(variable201, "Null", "Value", "a_b"),
					"_", `\u0000`,
				),
			}, ","))
		check(t, target.SaveReport(
			ctx, station.Identity(), request.ReportData(),
		))
	}

	check(t, target.SaveReport(ctx, station.Identity(), nil))

	// The second report has no characteristics (B07.FR.09), and a value with
	// U+0000.
	for _, given := range []string{characteristics201, ""} {
		check(t, target.SaveReport(ctx, station.Identity(),
			request201[notifyreport.Request](t, reportRequest201,
				described201+given+"}",
			).ReportData(),
		))
	}

	for seqNo, given := range []struct{ eventType, id string }{
		{updated201, transaction201},
		{endedType, "t1"},
		{started201, "T2"},
		{started201, transaction201},
		{updated201, transaction201},
		{updated201, "T3"},
	} {
		check(t, target.SaveTransactionEvent(ctx, station.Identity(),
			request201[transactionevent.Request](
				t, event201, given.eventType, seqNo, given.id,
			)))
	}
}

// read201 returns all that the reader gives for the station.
func read201(t *testing.T, source store201) []any {
	t.Helper()

	ctx, station := t.Context(), identity201(t, identityLower)

	loaded, err := source.ChargingStation(ctx, station)
	check(t, err)

	variables, err := source.Variables(ctx, station, "", all)
	check(t, err)

	second, err := source.Variables(ctx, station, "clock", oneRow)
	check(t, err)

	one, err := source.Transaction(ctx, station, transactionId201(t, "t1"))
	check(t, err)

	before := transactionId201(t, "t3")

	older, err := source.Transactions(ctx, station, &before, oneRow)
	check(t, err)

	return []any{loaded, variables, second, one, older}
}

// The PostgreSQL store gives the same state back as the in-memory store of
// the engine.
func TestStore201(t *testing.T) {
	t.Parallel()

	kept := postgres.NewStore201(testdb.Pool(t), operator.DefaultID)
	memory := memstore.New()

	fill201(t, kept)
	fill201(t, memory)

	got, want := read201(t, kept), read201(t, memory)
	for index := range want {
		if !reflect.DeepEqual(got[index], want[index]) {
			t.Errorf("got  %+v\nwant %+v", got[index], want[index])
		}
	}
}

func TestStore201_NotFound(t *testing.T) {
	t.Parallel()

	ctx, station := t.Context(), identity201(t, identity)
	kept := postgres.NewStore201(testdb.Pool(t), operator.DefaultID)
	unknown := transactionId201(t, "T9")

	_, err := kept.ChargingStation(ctx, station)
	wantError(t, err, store.ErrNotFound)

	_, err = kept.Transaction(ctx, station, unknown)
	wantError(t, err, store.ErrNotFound)

	_, err = kept.Transactions(ctx, station, &unknown, all)
	wantError(t, err, store.ErrNotFound)

	variables, err := kept.Variables(ctx, station, "", all)
	if err != nil || variables != nil {
		t.Errorf("Variables = %v, %v, want none", variables, err)
	}
}

// connected201 returns the event of a new connection.
func connected201(t *testing.T) domain.Record {
	t.Helper()

	return domain.Record{
		Identity:   identity201(t, identity),
		Event:      domain.Connected{Subprotocol: engine.OCPP201},
		ReceivedAt: time.Now(),
	}
}

// The engine applies a message again when it could not save the session. The
// same event is then there once, and another one, of a second answer, too.
func TestEventLog_messageTwice(t *testing.T) {
	t.Parallel()

	database := testdb.Pool(t)
	kept := postgres.NewStore201(database, operator.DefaultID)
	record := connected201(t)

	const (
		first, second = "m\x001", "m\x002"
		empty, cost   = `{}`, `{"totalCost":1}`
	)

	for _, save := range []struct{ message, response string }{
		{first, empty}, {first, empty}, {first, cost}, {second, empty},
	} {
		record.ReceivedAt = time.Now()
		record.Event = domain.MessageReceived{
			Action: ocpp201j.ActionTransactionEvent,
			Request: json.RawMessage(
				fmt.Sprintf(event201, updated201, oneRow, transaction201),
			),
			Response: json.RawMessage(save.response),
		}
		check(t, kept.SaveEvents(
			postgres.WithMessage(t.Context(), connectionOne, save.message),
			record,
		))
	}

	const different = 3

	eventsAfter(t, postgres.NewEventLog(database, operator.DefaultID),
		"", all, different)
}

// Every save writes its events.
func TestEventLog201(t *testing.T) {
	t.Parallel()

	ctx, database := t.Context(), testdb.Pool(t)
	kept := postgres.NewStore201(database, operator.DefaultID)
	log := postgres.NewEventLog(database, operator.DefaultID)
	station, given := station201(t), connected201(t)

	registerStation(t, database, identity)
	check(t, kept.SaveConnectionEvent(ctx, connectionOne, given))
	check(t, kept.SaveConnectionEvent(ctx, connectionOne, given))
	check(t, kept.SaveChargingStation(ctx, station, given))
	check(t, kept.SaveReport(ctx, station.Identity(), nil, given))
	check(t, kept.SaveEvents(ctx, given))
	check(t, kept.SaveTransactionEvent(ctx, station.Identity(),
		request201[transactionevent.Request](
			t, event201, started201, noRows, transaction201,
		), given))

	const saves = 5

	found, err := log.After(ctx, "", all)
	check(t, err)

	if len(found) != saves || found[noRows].GetStationId() != identity ||
		found[noRows].GetOcpp201().GetConnected() == nil {
		t.Errorf("After = %v, want %d connections", found, saves)
	}

	_, err = log.After(ctx, "99", all)
	wantError(t, err, events.ErrInvalidEventId)
}

// Every method names the fault of the database.
func TestStore201_ClosedDatabase(t *testing.T) {
	t.Parallel()

	ctx, station := t.Context(), station201(t)
	kept := postgres.NewStore201(closedDatabase(t), operator.DefaultID)
	id := transactionId201(t, transaction201)

	_, loadErr := kept.ChargingStation(ctx, station.Identity())
	_, variablesErr := kept.Variables(ctx, station.Identity(), "", all)
	_, oneErr := kept.Transaction(ctx, station.Identity(), id)
	_, listErr := kept.Transactions(ctx, station.Identity(), nil, all)

	for _, err := range []error{
		loadErr, variablesErr, oneErr, listErr,
		kept.SaveChargingStation(ctx, station),
		kept.SaveReport(ctx, station.Identity(), nil),
		kept.SaveEvents(ctx, connected201(t)),
		kept.SaveConnectionEvent(ctx, connectionOne, connected201(t)),
		kept.SaveTransactionEvent(ctx, station.Identity(),
			request201[transactionevent.Request](
				t, event201, updated201, noRows, transaction201,
			)),
	} {
		wantFault(t, err)
	}
}

// A row that breaks the spec gives an error, not a wrong answer.
func TestStore201_RefusesBrokenRows(t *testing.T) {
	t.Parallel()

	station := identity201(t, identity)

	for statement, read := range map[string]func(
		context.Context, store201,
	) error{
		`UPDATE station_state SET boot_request = '{}'`:       readStation,
		`UPDATE station_state SET registration_status = 'x'`: readStation,
		`UPDATE station_state SET triggered = '{}'`:          readStation,
		`UPDATE connector_status SET request = '{}'`:         readStation,
		`UPDATE connector_meter_value SET request = '{}'`:    readStation,
		`UPDATE device_variable SET report = '{}'`: func(
			ctx context.Context, source store201,
		) error {
			_, err := source.Variables(ctx, station, "", all)

			return err //nolint:wrapcheck // the test checks it
		},
		`UPDATE transaction SET start_request = '{}'`: func(
			ctx context.Context, source store201,
		) error {
			_, err := source.Transactions(ctx, station, nil, all)

			return err //nolint:wrapcheck // the test checks it
		},
	} {
		t.Run(statement, func(t *testing.T) {
			t.Parallel()

			database := testdb.Pool(t)
			kept := postgres.NewStore201(database, operator.DefaultID)
			fill201(t, kept)

			_, err := database.ExecContext(t.Context(), statement)
			check(t, err)

			if read(t.Context(), kept) == nil {
				t.Error("no error")
			}
		})
	}
}

func readStation(ctx context.Context, source store201) error {
	identity, err := ocpp201j.NewChargingStationIdentity(identity)
	if err != nil {
		return err //nolint:wrapcheck // the test checks it
	}

	_, err = source.ChargingStation(ctx, identity)

	return err //nolint:wrapcheck // the test checks it
}
