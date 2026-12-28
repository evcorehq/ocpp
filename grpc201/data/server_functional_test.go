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
	pb "github.com/evcorehq/ocppapi/ocpp201/data"
	"github.com/evcorehq/ocppapi/ocpp201/messages"
	pbtypes "github.com/evcorehq/ocppapi/ocpp201/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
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
	tooLarge     = 1001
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

// newServer returns a Server on a store with one Charging Station, the
// transactions T1 to T3 and the Variables V1 to V3.
func newServer(t *testing.T) *data.Server {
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

	return data.NewServer(memory)
}

func variable(name string) string {
	return `{"component":{"name":"C","evse":{"id":1}},"variable":{"name":"` +
		name + `"},"variableAttribute":[{"value":"1"}]}`
}

func TestGetChargingStation(t *testing.T) {
	t.Parallel()

	response, err := newServer(t).GetChargingStation(
		t.Context(), &pb.GetChargingStationRequest{StationId: "cs001"},
	)
	testutil.NoError(t, err)

	station := response.GetChargingStation()
	if station.GetStationId() != stationId || station.GetRegistrationStatus() !=
		accepted ||
		len(
			station.GetConnectors(),
		) != one || len(station.GetMeterValues()) != one {
		t.Fatalf("got %v", station)
	}

	check(t, station.GetBootNotification(),
		sample(t, "BootNotificationRequest"))
	check(t, station.GetConnectors()[zero].GetStatusNotification(),
		sample(t, "StatusNotificationRequest"))
	check(t, station.GetMeterValues()[zero], sample(t, "MeterValuesRequest"))
}

func TestGetChargingStation_notBooted(t *testing.T) {
	t.Parallel()

	memory := memstore.New()

	err := memory.SaveChargingStation(t.Context(),
		chargingstation.New(testutil.Identity(t, stationId)))
	testutil.NoError(t, err)

	response, err := data.NewServer(memory).GetChargingStation(
		t.Context(), &pb.GetChargingStationRequest{StationId: stationId},
	)
	if err != nil ||
		response.GetChargingStation().GetBootNotification() != nil {
		t.Errorf("got %v, %v", response, err)
	}
}

func TestGetTransaction(t *testing.T) {
	t.Parallel()

	response, err := newServer(t).GetTransaction(t.Context(),
		&pb.GetTransactionRequest{StationId: stationId, TransactionId: "t1"})
	testutil.NoError(t, err)

	found := response.GetTransaction()
	if found.GetTransactionId() != first || len(found.GetUpdated()) != one {
		t.Fatalf("got %v", found)
	}

	for seqNo, event := range []*messages.TransactionEventRequest{
		found.GetStarted(), found.GetUpdated()[zero], found.GetEnded(),
	} {
		check(t, event, transactionEvent(first, eventTypes()[seqNo], seqNo))
	}
}

// pages asks for each page of a list until there is no next page, and
// returns all the names.
func pages(
	t *testing.T,
	list func(token string) (names []string, next string),
) []string {
	t.Helper()

	found, token := list("")
	for token != "" {
		var names []string

		names, token = list(token)
		found = append(found, names...)
	}

	return found
}

func TestListTransactions(t *testing.T) {
	t.Parallel()

	server := newServer(t)

	found := pages(t, func(token string) ([]string, string) {
		response, err := server.ListTransactions(t.Context(),
			&pb.ListTransactionsRequest{
				StationId: stationId, PageSize: pageSize, PageToken: token,
			})
		testutil.NoError(t, err)

		names := make([]string, zero, pageSize)
		for _, given := range response.GetTransactions() {
			names = append(names, fmt.Sprint(given.GetTransactionId(),
				given.GetStarted() != nil, given.GetEnded() != nil,
				len(given.GetUpdated())))
		}

		return names, response.GetNextPageToken()
	})

	want := []string{"T3true true 0", "T2true true 0", "T1true true 0"}
	if !slices.Equal(found, want) {
		t.Errorf("got %q, want %q", found, want)
	}
}

func TestListVariables(t *testing.T) {
	t.Parallel()

	server := newServer(t)

	found := pages(t, func(token string) ([]string, string) {
		response, err := server.ListVariables(t.Context(),
			&pb.ListVariablesRequest{
				StationId: stationId, PageSize: pageSize, PageToken: token,
			})
		testutil.NoError(t, err)

		names := make([]string, zero, pageSize)
		for _, report := range response.GetVariables() {
			names = append(names, report.GetVariable().GetName())
		}

		for index, name := range names {
			check(t, response.GetVariables()[index], variable(name))
		}

		return names, response.GetNextPageToken()
	})

	if want := []string{"V1", "V2", "V3"}; !slices.Equal(found, want) {
		t.Errorf("got %q, want %q", found, want)
	}
}

// A Charging Station that reported nothing has no Variables.
func TestListVariables_none(t *testing.T) {
	t.Parallel()

	response, err := newServer(t).ListVariables(t.Context(),
		&pb.ListVariablesRequest{
			StationId: unknown, PageSize: zero, PageToken: "",
		})
	if err != nil || response.GetVariables() != nil {
		t.Errorf("got %v, %v; want no variables", response, err)
	}
}

// ask calls one method with a request made from the JSON of the API.
type ask func(context.Context, *data.Server) error

func station(stationId string) ask {
	return func(ctx context.Context, server *data.Server) error {
		_, err := server.GetChargingStation(
			ctx, &pb.GetChargingStationRequest{StationId: stationId},
		)

		return err //nolint:wrapcheck // the test checks the status
	}
}

func oneTransaction(stationId, transactionId string) ask {
	return func(ctx context.Context, server *data.Server) error {
		_, err := server.GetTransaction(ctx, &pb.GetTransactionRequest{
			StationId: stationId, TransactionId: transactionId,
		})

		return err //nolint:wrapcheck // the test checks the status
	}
}

func listed(stationId, token string, size int32) ask {
	return func(ctx context.Context, server *data.Server) error {
		_, err := server.ListTransactions(ctx, &pb.ListTransactionsRequest{
			StationId: stationId, PageSize: size, PageToken: token,
		})

		return err //nolint:wrapcheck // the test checks the status
	}
}

func variables(stationId, token string) ask {
	return func(ctx context.Context, server *data.Server) error {
		_, err := server.ListVariables(ctx, &pb.ListVariablesRequest{
			StationId: stationId, PageSize: zero, PageToken: token,
		})

		return err //nolint:wrapcheck // the test checks the status
	}
}

func TestServer_refuses(t *testing.T) {
	t.Parallel()

	server := newServer(t)

	for want, asks := range map[codes.Code]map[string]ask{
		codes.NotFound: {
			"unknown station":     station(unknown),
			"unknown transaction": oneTransaction(stationId, "T9"),
		},
		codes.InvalidArgument: {
			"no station id":        station(""),
			"bad station id":       station("a:b"),
			"no station":           oneTransaction("", first),
			"bad transaction id":   oneTransaction(stationId, "a b"),
			"list, no station":     listed("", "", zero),
			"negative size":        listed(stationId, "", -one),
			"large size":           listed(stationId, "", tooLarge),
			"no base64":            listed(stationId, "*", zero),
			"token without id":     listed(stationId, "YSBi", zero),
			"other token":          listed(stationId, "VDk", zero),
			"variables, no base64": variables(stationId, "*"),
		},
	} {
		for name, ask := range asks {
			if got := status.Code(ask(t.Context(), server)); got != want {
				t.Errorf("%s: got %s, want %s", name, got, want)
			}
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

func TestServer_readerFails(t *testing.T) {
	t.Parallel()

	server := data.NewServer(brokenReader{})
	ended, cancel := context.WithCancel(t.Context())
	cancel()

	for name, ask := range map[string]ask{
		"station":      station(stationId),
		"transaction":  oneTransaction(stationId, first),
		"transactions": listed(stationId, "", zero),
		"variables":    variables(stationId, ""),
	} {
		if got := status.Code(ask(t.Context(), server)); got != codes.Internal {
			t.Errorf("%s: got %s, want Internal", name, got)
		}

		if got := status.Code(ask(ended, server)); got != codes.Canceled {
			t.Errorf("%s: got %s, want Canceled", name, got)
		}
	}
}
