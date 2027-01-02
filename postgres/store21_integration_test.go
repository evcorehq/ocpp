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

	"github.com/evcorehq/ocpp/grpc21/data"
	"github.com/evcorehq/ocpp/grpcapi/events"
	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/ocpp/postgres"
	"github.com/evcorehq/ocpp21/chargingstation"
	domain "github.com/evcorehq/ocpp21/events"
	"github.com/evcorehq/ocpp21/memstore"
	"github.com/evcorehq/ocpp21/store"
	"github.com/evcorehq/ocpp21j"
	"github.com/evcorehq/ocpp21messages/bootnotification"
	"github.com/evcorehq/ocpp21messages/metervalues"
	"github.com/evcorehq/ocpp21messages/notifyreport"
	"github.com/evcorehq/ocpp21messages/statusnotification"
	"github.com/evcorehq/ocpp21messages/transactionevent"
	types "github.com/evcorehq/ocpp21types"
	"github.com/evcorehq/ocppcore/engine"
	"github.com/evcorehq/testkit/testdb"
)

// Payloads of OCPP 2.1 Part 2.
const (
	bootRequest21 = `{"reason":"PowerUp","chargingStation":{"model":"M1",` +
		`"vendorName":"V1","serialNumber":"secret","modem":{"iccid":"1"}},` +
		`"customData":{"vendorId":"org.example","note":"secret"}}`
	statusRequest21 = `{"timestamp":"2026-12-25T10:00:00.5Z",` +
		`"connectorStatus":%q,"evseId":%d,"connectorId":1}`
	valuesRequest21 = `{"evseId":%d,"meterValue":[{"timestamp":` +
		`"2026-12-25T10:00:00Z","sampledValue":[{"value":20.50}]}]}`
	reportRequest21 = `{"requestId":1,"seqNo":0,` +
		`"generatedAt":"2026-12-25T10:00:00Z","reportData":[%s]}`
	variable21 = `{"component":{"name":%q},"variable":{"name":%q},` +
		`"variableAttribute":[{"value":%q}]}`
	described21 = `{"component":{"name":"EVSE","evse":{"id":1}},` +
		`"variable":{"name":"AvailabilityState"},` +
		`"variableAttribute":[{"value":"a\u0000b"}]`
	characteristics21 = `,"variableCharacteristics":` +
		`{"dataType":"OptionList","supportsMonitoring":true,` +
		`"valuesList":"Available,\u0000,Occupied"}`
	event21 = `{"eventType":%q,"seqNo":%d,` +
		`"timestamp":"2026-12-25T10:00:00Z","triggerReason":"Trigger",` +
		`"transactionInfo":{"transactionId":%q},` +
		`"idToken":{"idToken":"DRIVER-7","type":"Central"}}`
)

// store21 is a store of the OCPP 2.1 engine with its reader.
type store21 interface {
	store.Store
	data.Reader
}

// request21 returns the OCPP 2.1 request of a payload.
//
//nolint:ireturn // Q is a message type.
func request21[Q ocpp21j.RequestPayload](
	t *testing.T,
	payload string,
	values ...any,
) Q {
	t.Helper()

	decoded, err := ocpp21j.DecodeRequest[Q](
		json.RawMessage(fmt.Sprintf(payload, values...)),
	)
	check(t, err)

	return decoded
}

func identity21(
	t *testing.T,
	name string,
) ocpp21j.ChargingStationIdentity {
	t.Helper()

	made, err := ocpp21j.NewChargingStationIdentity(name)
	check(t, err)

	return made
}

func transactionId21(t *testing.T, name string) types.IdentifierString36 {
	t.Helper()

	made, err := types.NewIdentifierString36(name)
	check(t, err)

	return made
}

// station21 returns a Charging Station with every kind of state.
func station21(t *testing.T) chargingstation.ChargingStation {
	t.Helper()

	station, err := chargingstation.New(identity21(t, identity)).Boot(
		request21[bootnotification.Request](t, bootRequest21),
		types.RegistrationStatusEnumTypePending,
	)
	check(t, err)

	for evseId, status := range []string{"Unavailable", "Occupied", "Faulted"} {
		station = station.ReportStatus(
			request21[statusnotification.Request](
				t, statusRequest21, status, evseId,
			), received(t),
		).RecordMeterValues(
			request21[metervalues.Request](t, valuesRequest21, evseId),
		)
	}

	station, _ = station.Trigger(chargingstation.Instruction{
		MessageId: askedID, Message: chargingstation.Message{
			Action: ocpp21j.ActionNotifyReport, RequestId: new(reportID),
			EvseId: nil, ConnectorId: nil, CertificateType: "",
			TransactionId: nil, SeqNo: nil,
		},
		Once: false, Accepted: false, Done: nil, Events: nil,
		Connectors: nil,
	}).Trigger(chargingstation.Instruction{
		MessageId: otherID, Message: chargingstation.Message{
			Action: ocpp21j.ActionStatusNotification, RequestId: nil,
			EvseId: new(firstEvse), ConnectorId: new(secondEvse),
			CertificateType: "V2GCertificate", TransactionId: new(otherID),
			SeqNo: new(reportID),
		},
		Once: true, Accepted: false, Done: []int32{secondEvse},
		Events: []chargingstation.Event{{
			Number: int(reportID), TransactionId: otherID,
			EvseId: new(firstEvse), SeqNo: new(reportID),
		}},
		Connectors: []chargingstation.Connector{{
			EvseId: firstEvse, ConnectorId: secondEvse,
		}},
	}).Accept(otherID)

	return station
}

// fill21 saves the same state in any store: a Charging Station, a device
// model whose variables come twice, and three transactions whose events come
// in any order.
// The event types and the transaction of the tests.
const (
	started21     = "Started"
	updated21     = "Updated"
	transaction21 = "T1"
)

func fill21(t *testing.T, target store.Store) {
	t.Helper()

	ctx, station := t.Context(), station21(t)

	check(t, target.SaveChargingStation(
		ctx, chargingstation.New(station.Identity()),
	))
	check(t, target.SaveChargingStation(ctx, station))

	for _, value := range []string{"1", "2"} {
		request := request21[notifyreport.Request](t, reportRequest21,
			strings.Join([]string{
				fmt.Sprintf(variable21, "SecurityCtrlr", "Identity", value),
				fmt.Sprintf(variable21, "Clock", "TimeSource", value),
				fmt.Sprintf(variable21, "CLOCK", "TimeSource", value+"x"),
				strings.ReplaceAll(
					fmt.Sprintf(variable21, "Null", "Value", "a_b"),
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
	for _, given := range []string{characteristics21, ""} {
		check(t, target.SaveReport(ctx, station.Identity(),
			request21[notifyreport.Request](t, reportRequest21,
				described21+given+"}",
			).ReportData(),
		))
	}

	for seqNo, given := range []struct{ eventType, id string }{
		{updated21, transaction21},
		{endedType, "t1"},
		{started21, "T2"},
		{started21, transaction21},
		{updated21, transaction21},
		{updated21, "T3"},
	} {
		check(t, target.SaveTransactionEvent(ctx, station.Identity(),
			request21[transactionevent.Request](
				t, event21, given.eventType, seqNo, given.id,
			)))
	}
}

// read21 returns all that the reader gives for the station.
func read21(t *testing.T, source store21) []any {
	t.Helper()

	ctx, station := t.Context(), identity21(t, identityLower)

	loaded, err := source.ChargingStation(ctx, station)
	check(t, err)

	variables, err := source.Variables(ctx, station, "", all)
	check(t, err)

	second, err := source.Variables(ctx, station, "clock", oneRow)
	check(t, err)

	one, err := source.Transaction(ctx, station, transactionId21(t, "t1"))
	check(t, err)

	before := transactionId21(t, "t3")

	older, err := source.Transactions(ctx, station, &before, oneRow)
	check(t, err)

	return []any{loaded, variables, second, one, older}
}

// The PostgreSQL store gives the same state back as the in-memory store of
// the engine.
func TestStore21(t *testing.T) {
	t.Parallel()

	kept := postgres.NewStore21(testdb.Pool(t), operator.DefaultID)
	memory := memstore.New()

	fill21(t, kept)
	fill21(t, memory)

	got, want := read21(t, kept), read21(t, memory)
	for index := range want {
		if !reflect.DeepEqual(got[index], want[index]) {
			t.Errorf("got  %+v\nwant %+v", got[index], want[index])
		}
	}
}

func TestStore21_NotFound(t *testing.T) {
	t.Parallel()

	ctx, station := t.Context(), identity21(t, identity)
	kept := postgres.NewStore21(testdb.Pool(t), operator.DefaultID)
	unknown := transactionId21(t, "T9")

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

// connected21 returns the event of a new connection.
func connected21(t *testing.T) domain.Record {
	t.Helper()

	return domain.Record{
		Identity:   identity21(t, identity),
		Event:      domain.Connected{Subprotocol: engine.OCPP21},
		ReceivedAt: time.Now(),
	}
}

// Every save writes its events.
func TestEventLog21(t *testing.T) {
	t.Parallel()

	ctx, database := t.Context(), testdb.Pool(t)
	kept := postgres.NewStore21(database, operator.DefaultID)
	log := postgres.NewEventLog(database, operator.DefaultID)
	station, given := station21(t), connected21(t)

	registerStation(t, database, identity)
	check(t, kept.SaveConnectionEvent(ctx, connectionOne, given))
	check(t, kept.SaveConnectionEvent(ctx, connectionOne, given))
	check(t, kept.SaveChargingStation(ctx, station, given))
	check(t, kept.SaveReport(ctx, station.Identity(), nil, given))
	check(t, kept.SaveEvents(ctx, given))
	check(t, kept.SaveTransactionEvent(ctx, station.Identity(),
		request21[transactionevent.Request](
			t, event21, started21, noRows, transaction21,
		), given))

	const saves = 5

	found, err := log.After(ctx, "", all)
	check(t, err)

	if len(found) != saves || found[noRows].GetStationId() != identity ||
		found[noRows].GetOcpp21().GetConnected() == nil {
		t.Errorf("After = %v, want %d connections", found, saves)
	}

	_, err = log.After(ctx, "99", all)
	wantError(t, err, events.ErrInvalidEventId)
}

// Every method names the fault of the database.
func TestStore21_ClosedDatabase(t *testing.T) {
	t.Parallel()

	ctx, station := t.Context(), station21(t)
	kept := postgres.NewStore21(closedDatabase(t), operator.DefaultID)
	id := transactionId21(t, transaction21)

	_, loadErr := kept.ChargingStation(ctx, station.Identity())
	_, variablesErr := kept.Variables(ctx, station.Identity(), "", all)
	_, oneErr := kept.Transaction(ctx, station.Identity(), id)
	_, listErr := kept.Transactions(ctx, station.Identity(), nil, all)

	for _, err := range []error{
		loadErr, variablesErr, oneErr, listErr,
		kept.SaveChargingStation(ctx, station),
		kept.SaveReport(ctx, station.Identity(), nil),
		kept.SaveEvents(ctx, connected21(t)),
		kept.SaveConnectionEvent(ctx, connectionOne, connected21(t)),
		kept.SaveTransactionEvent(ctx, station.Identity(),
			request21[transactionevent.Request](
				t, event21, updated21, noRows, transaction21,
			)),
	} {
		wantFault(t, err)
	}
}

// A row that breaks the spec gives an error, not a wrong answer.
func TestStore21_RefusesBrokenRows(t *testing.T) {
	t.Parallel()

	station := identity21(t, identity)

	for statement, read := range map[string]func(
		context.Context, store21,
	) error{
		`UPDATE station_state SET boot_request = '{}'`:       readStation21,
		`UPDATE station_state SET registration_status = 'x'`: readStation21,
		`UPDATE station_state SET triggered = '{}'`:          readStation21,
		`UPDATE connector_status SET request = '{}'`:         readStation21,
		`UPDATE connector_meter_value SET request = '{}'`:    readStation21,
		`UPDATE device_variable SET report = '{}'`: func(
			ctx context.Context, source store21,
		) error {
			_, err := source.Variables(ctx, station, "", all)

			return err //nolint:wrapcheck // the test checks it
		},
		`UPDATE transaction SET start_request = '{}'`: func(
			ctx context.Context, source store21,
		) error {
			_, err := source.Transactions(ctx, station, nil, all)

			return err //nolint:wrapcheck // the test checks it
		},
	} {
		t.Run(statement, func(t *testing.T) {
			t.Parallel()

			database := testdb.Pool(t)
			kept := postgres.NewStore21(database, operator.DefaultID)
			fill21(t, kept)

			_, err := database.ExecContext(t.Context(), statement)
			check(t, err)

			if read(t.Context(), kept) == nil {
				t.Error("no error")
			}
		})
	}
}

func readStation21(ctx context.Context, source store21) error {
	identity, err := ocpp21j.NewChargingStationIdentity(identity)
	if err != nil {
		return err //nolint:wrapcheck // the test checks it
	}

	_, err = source.ChargingStation(ctx, identity)

	return err //nolint:wrapcheck // the test checks it
}
