//go:build !unit && !integration

package data_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/evcorehq/ocpp/grpc201/data"
	"github.com/evcorehq/ocpp/grpc201/internal/pbconv"
	"github.com/evcorehq/ocpp/grpc201/internal/testutil"
	shared "github.com/evcorehq/ocpp/grpcapi/data"
	"github.com/evcorehq/ocpp201/chargingstation"
	"github.com/evcorehq/ocpp201/devicemodel"
	"github.com/evcorehq/ocpp201/memstore"
	"github.com/evcorehq/ocpp201/transaction"
	"github.com/evcorehq/ocpp201j"
	"github.com/evcorehq/ocpp201messages/bootnotification"
	"github.com/evcorehq/ocpp201messages/metervalues"
	"github.com/evcorehq/ocpp201messages/notifyreport"
	"github.com/evcorehq/ocpp201messages/statusnotification"
	"github.com/evcorehq/ocpp201messages/transactionevent"
	types "github.com/evcorehq/ocpp201types"
	"github.com/evcorehq/ocppapi/ocpp201/messages"
	pbtypes "github.com/evcorehq/ocppapi/ocpp201/types"
	"github.com/evcorehq/ocppapi/specjson"
	"google.golang.org/protobuf/proto"
)

const (
	root         = ".."
	stationId    = "CS001"
	unknown      = "CS404"
	transactions = 3
	pageSize     = 2
	zero         = 0
	one          = 1
	first        = "T1"
)

func sample(t *testing.T, message string) string {
	t.Helper()

	return string(testutil.Payload(t, root, message).Full)
}

func check(t *testing.T, got proto.Message, want string) {
	t.Helper()

	text, err := pbconv.ToJSON(got)
	testutil.NoError(t, err)

	testutil.CheckJSON(t, text, json.RawMessage(want))
}

func newStation(t *testing.T) chargingstation.ChargingStation {
	t.Helper()

	station, err := chargingstation.New(testutil.Identity(t, stationId)).Boot(
		testutil.Request[bootnotification.Request](
			t, sample(t, "BootNotificationRequest"),
		), types.RegistrationStatusEnumTypeAccepted,
	)
	testutil.NoError(t, err)

	return station.ReportStatus(testutil.Request[statusnotification.Request](
		t, sample(t, "StatusNotificationRequest"),
	), time.Now()).RecordMeterValues(testutil.Request[metervalues.Request](
		t, sample(t, "MeterValuesRequest"),
	))
}

func transactionEvent(id, eventType string, seqNo int) string {
	return fmt.Sprintf(`{"eventType":%q,"seqNo":%d,
		"timestamp":"2026-12-25T10:00:00Z","triggerReason":"Trigger",
		"transactionInfo":{"transactionId":%q}}`, eventType, seqNo, id)
}

// accepted has a short name for the limit of the line.
const accepted = pbtypes.
	RegistrationStatusEnumType_REGISTRATION_STATUS_ENUM_TYPE_ACCEPTED

// eventTypes returns the eventType of each event of a transaction.
func eventTypes() []string {
	return []string{"Started", "Updated", "Ended"}
}

// newSource returns a Source on a store with one Charging Station, the
// transactions T1 to T3 and the Variables V1 to V3.
func newSource(t *testing.T) *data.Source {
	t.Helper()

	memory := memstore.New()
	station := newStation(t)
	identity := station.Identity()

	testutil.NoError(t, memory.SaveChargingStation(t.Context(), station))

	for number := one; number <= transactions; number++ {
		for seqNo, eventType := range eventTypes() {
			event := testutil.Request[transactionevent.Request](t,
				transactionEvent(
					fmt.Sprintf("T%d", number), eventType, seqNo,
				))
			testutil.NoError(t, memory.SaveTransactionEvent(
				t.Context(), identity, event,
			))
		}
	}

	report := testutil.Request[notifyreport.Request](t, `{"requestId":1,
		"seqNo":0,"generatedAt":"2026-12-25T10:00:00Z","reportData":[`+
		variable("V3")+","+variable("V1")+","+variable("V2")+`]}`)
	testutil.NoError(t, memory.SaveReport(
		t.Context(), identity, report.ReportData(),
	))

	return data.NewSource(memory)
}

func variable(name string) string {
	return `{"component":{"name":"C","evse":{"id":1}},"variable":{"name":"` +
		name + `"},"variableAttribute":[{"type":"Actual","value":"1",` +
		`"mutability":"ReadOnly"}],"variableCharacteristics":{"unit":"W",` +
		`"dataType":"decimal","minLimit":0.5,"maxLimit":22000,` +
		`"supportsMonitoring":true}}`
}

func TestState(t *testing.T) {
	t.Parallel()

	response, err := newSource(t).State(t.Context(), "cs001")
	testutil.NoError(t, err)

	station := response.GetOcpp201()
	if station.GetStationId() != stationId ||
		station.GetRegistrationStatus() != accepted ||
		len(station.GetConnectors()) != one ||
		len(station.GetMeterValues()) != one {
		t.Fatalf("got %v", station)
	}

	check(t, station.GetBootNotification(),
		sample(t, "BootNotificationRequest"))
	check(t, station.GetConnectors()[zero].GetStatusNotification(),
		sample(t, "StatusNotificationRequest"))
	check(t, station.GetMeterValues()[zero], sample(t, "MeterValuesRequest"))
}

func TestState_notBooted(t *testing.T) {
	t.Parallel()

	memory := memstore.New()

	err := memory.SaveChargingStation(t.Context(),
		chargingstation.New(testutil.Identity(t, stationId)))
	testutil.NoError(t, err)

	response, err := data.NewSource(memory).State(t.Context(), stationId)
	if err != nil || response.GetOcpp201().GetBootNotification() != nil {
		t.Errorf("got %v, %v", response, err)
	}
}

func TestTransaction(t *testing.T) {
	t.Parallel()

	response, err := newSource(t).Transaction(t.Context(), stationId, "t1")
	testutil.NoError(t, err)

	found := response.GetOcpp201()
	if found.GetTransactionId() != first || len(found.GetUpdated()) != one {
		t.Fatalf("got %v", found)
	}

	for seqNo, event := range []*messages.TransactionEventRequest{
		found.GetStarted(), found.GetUpdated()[zero], found.GetEnded(),
	} {
		check(t, event, transactionEvent(first, eventTypes()[seqNo], seqNo))
	}
}

func TestTransactions(t *testing.T) {
	t.Parallel()

	for before, want := range map[string][]string{
		"":   {"T3true true 0", "T2true true 0"},
		"T2": {"T1true true 0"},
		"T1": {},
	} {
		found, err := newSource(t).Transactions(
			t.Context(), stationId, before, pageSize,
		)
		testutil.NoError(t, err)

		names := make([]string, len(found))
		for index, one := range found {
			given := one.GetOcpp201()
			names[index] = fmt.Sprint(given.GetTransactionId(),
				given.GetStarted() != nil, given.GetEnded() != nil,
				len(given.GetUpdated()))
		}

		if !slices.Equal(names, want) {
			t.Errorf("before %q: got %q, want %q", before, names, want)
		}
	}
}

// Each variable has the form of OCPP 2.1, and its key gives the ones after it.
func TestVariables(t *testing.T) {
	t.Parallel()

	source := newSource(t)
	key := ""

	for _, want := range [][]string{{"V1", "V2"}, {"V3"}, {}} {
		found, err := source.Variables(t.Context(), stationId, key, pageSize)
		testutil.NoError(t, err)

		names := make([]string, len(found))
		for index, given := range found {
			names[index] = given.Report.GetVariable().GetName()
			key = given.Key

			text, err := specjson.Marshal(given.Report)
			testutil.NoError(t, err)
			testutil.CheckJSON(
				t, text, json.RawMessage(variable(names[index])),
			)
		}

		if !slices.Equal(names, want) {
			t.Errorf("got %q, want %q", names, want)
		}
	}
}

// No station of the version can have this identity (Part 4, section 3.1.1).
const invalidIdentity = "a:b"

func TestSource_none(t *testing.T) {
	t.Parallel()

	source := newSource(t)

	for _, stationID := range []string{unknown, invalidIdentity} {
		variables, err := source.Variables(t.Context(), stationID, "", pageSize)
		if err != nil || len(variables) != zero {
			t.Errorf("%s: got %v, %v; want no variables",
				stationID, variables, err)
		}

		found, err := source.Transactions(t.Context(), stationID, "", pageSize)
		if err != nil || len(found) != zero {
			t.Errorf("%s: got %v, %v; want no transactions",
				stationID, found, err)
		}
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

func oneTransaction(station, id string) ask {
	return func(ctx context.Context, source *data.Source) error {
		_, err := source.Transaction(ctx, station, id)

		return err //nolint:wrapcheck // the test checks the error
	}
}

func listed(before string) ask {
	return func(ctx context.Context, source *data.Source) error {
		_, err := source.Transactions(ctx, stationId, before, pageSize)

		return err //nolint:wrapcheck // the test checks the error
	}
}

func TestSource_notFound(t *testing.T) {
	t.Parallel()

	source := newSource(t)

	for name, ask := range map[string]ask{
		"unknown station":         state(unknown),
		"invalid station":         state(invalidIdentity),
		"transaction, no station": oneTransaction(invalidIdentity, first),
		"unknown transaction":     oneTransaction(stationId, "T9"),
		"invalid transaction":     oneTransaction(stationId, "a b"),
		"before an unknown one":   listed("T9"),
		"before an invalid one":   listed("a b"),
	} {
		err := ask(t.Context(), source)
		if !errors.Is(err, shared.ErrNotFound) {
			t.Errorf("%s: got %v, want ErrNotFound", name, err)
		}
	}
}

var errBroken = errors.New("broken")

// brokenReader fails every read.
type brokenReader struct{}

func (brokenReader) ChargingStation(
	context.Context, ocpp201j.ChargingStationIdentity,
) (chargingstation.ChargingStation, error) {
	return chargingstation.ChargingStation{}, errBroken
}

func (brokenReader) Transaction(
	context.Context, ocpp201j.ChargingStationIdentity,
	types.IdentifierString36,
) (transaction.Transaction, error) {
	return transaction.Transaction{}, errBroken
}

func (brokenReader) Transactions(
	context.Context, ocpp201j.ChargingStationIdentity,
	*types.IdentifierString36, int,
) ([]transaction.Transaction, error) {
	return nil, errBroken
}

func (brokenReader) Variables(
	context.Context, ocpp201j.ChargingStationIdentity, devicemodel.Key, int,
) ([]types.ReportDataType, error) {
	return nil, errBroken
}

func TestSource_readerFails(t *testing.T) {
	t.Parallel()

	source := data.NewSource(brokenReader{})

	for name, ask := range map[string]ask{
		"station":      state(stationId),
		"transaction":  oneTransaction(stationId, first),
		"transactions": listed(""),
		"variables": func(ctx context.Context, source *data.Source) error {
			_, err := source.Variables(ctx, stationId, "", pageSize)

			return err //nolint:wrapcheck // the test checks the error
		},
	} {
		err := ask(t.Context(), source)
		if !errors.Is(err, errBroken) || errors.Is(err, shared.ErrNotFound) {
			t.Errorf("%s: got %v, want the error of the store", name, err)
		}
	}
}
