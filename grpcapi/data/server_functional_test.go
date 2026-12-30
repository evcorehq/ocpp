//go:build !unit && !integration

package data_test

import (
	"context"
	"encoding/base64"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/evcorehq/ocpp/grpcapi/data"
	pb "github.com/evcorehq/ocppapi/data"
	data16 "github.com/evcorehq/ocppapi/ocpp16/data"
	data201 "github.com/evcorehq/ocppapi/ocpp201/data"
	data21 "github.com/evcorehq/ocppapi/ocpp21/data"
	"github.com/evcorehq/ocppapi/ocpp21/types"
	"github.com/evcorehq/ocppapi/translate"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	// changed is a station that spoke every version, and 2.1 last. It has
	// reported no state in 2.1 yet.
	changed = "CS001"
	// old is a station of OCPP 1.6.
	old = "CS002"
	// never is a station that never connected.
	never = "CS404"
)

var errBroken = errors.New("broken")

type versions map[string]translate.Version

func (v versions) LastVersion(
	_ context.Context, stationID string,
) (translate.Version, error) {
	version, known := v[stationID]
	if !known {
		return "", data.ErrNotFound
	}

	return version, nil
}

// source has the state of one OCPP version.
type source struct {
	err error
	// states has the stations with a state.
	states []string
	// transactions has the ids of the transactions of the station changed,
	// the newest first.
	transactions []string
	version      translate.Version
}

func (s source) State(
	_ context.Context, stationID string,
) (*pb.GetStateResponse, error) {
	if s.err != nil {
		return nil, s.err
	}

	if !slices.Contains(s.states, stationID) {
		return nil, data.ErrNotFound
	}

	state := new(pb.GetStateResponse)

	switch s.version {
	case translate.OCPP16:
		state.State = &pb.GetStateResponse_Ocpp16{
			Ocpp16: new(data16.ChargePoint),
		}
	case translate.OCPP201:
		state.State = &pb.GetStateResponse_Ocpp201{
			Ocpp201: new(data201.ChargingStation),
		}
	case translate.OCPP21:
		state.State = &pb.GetStateResponse_Ocpp21{
			Ocpp21: new(data21.ChargingStation),
		}
	default:
	}

	return state, nil
}

func (s source) Transaction(
	_ context.Context, stationID, transactionID string,
) (*pb.Transaction, error) {
	if s.err != nil {
		return nil, s.err
	}

	if stationID != changed || !slices.Contains(s.transactions, transactionID) {
		return nil, data.ErrNotFound
	}

	return newTransaction(s.version, transactionID), nil
}

func (s source) Transactions(
	_ context.Context, stationID, before string, limit int,
) ([]*pb.Transaction, error) {
	if s.err != nil || stationID != changed {
		return nil, s.err
	}

	rest := s.transactions

	if before != "" {
		index := slices.Index(rest, before)
		if index == notFound {
			return nil, data.ErrNotFound
		}

		rest = rest[index+one:]
	}

	var found []*pb.Transaction
	for _, transactionID := range rest[:min(limit, len(rest))] {
		found = append(found, newTransaction(s.version, transactionID))
	}

	return found, nil
}

// newTransaction returns a transaction in the form of the version.
func newTransaction(
	version translate.Version, transactionID string,
) *pb.Transaction {
	found := new(pb.Transaction)

	switch version {
	case translate.OCPP16:
		own := new(data16.Transaction)

		number, err := strconv.ParseInt(transactionID, decimal, bits32)
		if err == nil {
			own.TransactionId = int32(number)
		}

		found.Transaction = &pb.Transaction_Ocpp16{Ocpp16: own}
	case translate.OCPP201:
		own := new(data201.Transaction)
		own.TransactionId = transactionID
		found.Transaction = &pb.Transaction_Ocpp201{Ocpp201: own}
	case translate.OCPP21:
		own := new(data21.Transaction)
		own.TransactionId = transactionID
		found.Transaction = &pb.Transaction_Ocpp21{Ocpp21: own}
	default:
	}

	return found
}

// model is a source with a device model.
type model struct {
	source

	names []string
}

func (m model) Variables(
	_ context.Context, _, after string, limit int,
) ([]data.Variable, error) {
	if m.err != nil {
		return nil, m.err
	}

	var found []data.Variable

	for _, name := range m.names {
		if name > after && len(found) < limit {
			report := new(types.ReportDataType)
			report.Variable = new(types.VariableType)
			report.Variable.Name = name

			found = append(found, data.Variable{Report: report, Key: name})
		}
	}

	return found, nil
}

// newServer returns a server with the stations of the tests. Each source
// fails with err when it is one.
func newServer(err error) *data.Server {
	return data.NewServer(
		versions{changed: translate.OCPP21, old: translate.OCPP16},
		map[translate.Version]data.Source{
			translate.OCPP16: source{
				err: err, version: translate.OCPP16,
				states:       []string{changed, old},
				transactions: []string{inBoth, "7"},
			},
			translate.OCPP201: model{names: []string{"A"}, source: source{
				err: err, version: translate.OCPP201,
				states:       []string{changed},
				transactions: []string{"B1"},
			}},
			translate.OCPP21: model{
				names: []string{"V1", "V2", "V3"},
				source: source{
					err: err, version: translate.OCPP21,
					states:       nil,
					transactions: []string{"C2", inBoth},
				},
			},
		},
	)
}

// The state has the form of the version in which the station reported it.
func TestGetState(t *testing.T) {
	t.Parallel()

	server := newServer(nil)

	got, err := server.GetState(
		t.Context(), &pb.GetStateRequest{StationId: old},
	)
	if err != nil || got.GetOcpp16() == nil {
		t.Errorf("OCPP 1.6: got %v, %v", got, err)
	}

	// It has reported nothing in 2.1 yet: the newest older state counts.
	got, err = server.GetState(
		t.Context(), &pb.GetStateRequest{StationId: changed},
	)
	if err != nil || got.GetOcpp201() == nil {
		t.Errorf("changed station: got %v, %v", got, err)
	}
}

// name returns the version and the id of a transaction.
func name(found *pb.Transaction) string {
	switch {
	case found.GetOcpp16() != nil:
		id := int(found.GetOcpp16().GetTransactionId())

		return "1.6 " + strconv.Itoa(id)
	case found.GetOcpp201() != nil:
		return "2.0.1 " + found.GetOcpp201().GetTransactionId()
	default:
		return "2.1 " + found.GetOcpp21().GetTransactionId()
	}
}

// The transactions of the station changed, as name gives them.
const (
	// inBoth is the id of a transaction in OCPP 1.6 and one in OCPP 2.1.
	inBoth  = "42"
	first16 = "1.6 7"
	last16  = "1.6 42"
	only201 = "2.0.1 B1"
	first21 = "2.1 42"
	last21  = "2.1 C2"
)

// notFound is the index of an item that is not there.
const notFound = -1

// The base and the size of the transactionId of OCPP 1.6.
const (
	decimal = 10
	bits32  = 32
)

// Sizes of a page.
const (
	zero = iota
	one
	two
	three
	_
	five
)

func TestGetTransaction(t *testing.T) {
	t.Parallel()

	for transactionID, want := range map[string]string{
		"7": first16, "B1": only201, "C2": last21,
		// The newest version has it too.
		inBoth: first21,
	} {
		got, err := newServer(nil).GetTransaction(t.Context(),
			&pb.GetTransactionRequest{
				StationId: changed, TransactionId: transactionID,
			})
		if err != nil || name(got.GetTransaction()) != want {
			t.Errorf("%s: got %v, %v; want %s", transactionID, got, err, want)
		}
	}
}

// pages reads every page, and returns the items of each one.
func pages(
	t *testing.T, list func(token string) ([]string, string, error),
) [][]string {
	t.Helper()

	var found [][]string

	for token, more := "", true; more; more = token != "" {
		names, next, err := list(token)
		if err != nil {
			t.Fatal(err)
		}

		found = append(found, names)
		token = next
	}

	return found
}

func TestListTransactions(t *testing.T) {
	t.Parallel()

	all := []string{last21, first21, only201, last16, first16}

	// The size of a page, and the pages. Without a size, one page has them all.
	for size, want := range map[int32][][]string{
		zero:  {all},
		one:   {{last21}, {first21}, {only201}, {last16}, {first16}},
		two:   {{last21, first21}, {only201, last16}, {first16}},
		three: {{last21, first21, only201}, {last16, first16}},
		five:  {all},
	} {
		got := pages(t, func(token string) ([]string, string, error) {
			page, err := newServer(nil).ListTransactions(t.Context(),
				&pb.ListTransactionsRequest{
					StationId: changed, PageSize: size, PageToken: token,
				})

			names := make([]string, zero, len(page.GetTransactions()))
			for _, found := range page.GetTransactions() {
				names = append(names, name(found))
			}

			return names, page.GetNextPageToken(), err
		})
		if !slices.EqualFunc(got, want, slices.Equal) {
			t.Errorf("size %d: got %q, want %q", size, got, want)
		}
	}
}

func TestListVariables(t *testing.T) {
	t.Parallel()

	got := pages(t, func(token string) ([]string, string, error) {
		page, err := newServer(nil).ListVariables(t.Context(),
			&pb.ListVariablesRequest{
				StationId: changed, PageSize: two, PageToken: token,
			})

		names := make([]string, zero, len(page.GetVariables()))
		for _, found := range page.GetVariables() {
			names = append(names, found.GetVariable().GetName())
		}

		return names, page.GetNextPageToken(), err
	})

	want := [][]string{{"V1", "V2"}, {"V3"}}
	if !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// ask calls one method of the server.
type ask func(ctx context.Context, server *data.Server) error

func state(id string) ask {
	return func(ctx context.Context, server *data.Server) error {
		_, err := server.GetState(ctx, &pb.GetStateRequest{StationId: id})

		return err //nolint:wrapcheck // the test checks the status
	}
}

func transaction(station, id string) ask {
	return func(ctx context.Context, server *data.Server) error {
		_, err := server.GetTransaction(ctx, &pb.GetTransactionRequest{
			StationId: station, TransactionId: id,
		})

		return err //nolint:wrapcheck // the test checks the status
	}
}

func transactions(station, token string, size int32) ask {
	return func(ctx context.Context, server *data.Server) error {
		_, err := server.ListTransactions(ctx, &pb.ListTransactionsRequest{
			StationId: station, PageSize: size,
			PageToken: base64.RawURLEncoding.EncodeToString([]byte(token)),
		})

		return err //nolint:wrapcheck // the test checks the status
	}
}

func variables(station, token string) ask {
	return func(ctx context.Context, server *data.Server) error {
		_, err := server.ListVariables(ctx, &pb.ListVariablesRequest{
			StationId: station, PageSize: zero, PageToken: token,
		})

		return err //nolint:wrapcheck // the test checks the status
	}
}

func TestServer_refuses(t *testing.T) {
	t.Parallel()

	const negative, tooLarge = -1, 1001

	for want, asks := range map[codes.Code]map[string]ask{
		codes.NotFound: {
			"state, never connected":     state(never),
			"variables, never connected": variables(never, ""),
			"unknown transaction":        transaction(changed, "X"),
		},
		codes.FailedPrecondition: {
			"no device model in 1.6": variables(old, ""),
		},
		codes.InvalidArgument: {
			"state, no station":        state(""),
			"transaction, no station":  transaction("", inBoth),
			"no transaction id":        transaction(changed, ""),
			"invalid transaction id":   transaction(changed, "a b"),
			"transactions, no station": transactions("", "", zero),
			"negative size":            transactions(changed, "", negative),
			"large size":               transactions(changed, "", tooLarge),
			"token without version":    transactions(changed, inBoth, zero),
			"token of no version":      transactions(changed, "3.0 42", zero),
			"token without id":         transactions(changed, "2.1 ", zero),
			"token of no transaction":  transactions(changed, "2.1 X", zero),
			"token with U+0000":        transactions(changed, "2.1 \x00", zero),
			"token of no text":         transactions(changed, "2.1 \xff", zero),
			"no base64":                variables(changed, "*"),
		},
		codes.OK: {
			"no transactions": transactions(never, "", zero),
		},
	} {
		for name, ask := range asks {
			err := ask(t.Context(), newServer(nil))
			if status.Code(err) != want {
				t.Errorf("%s: got %v, want %s", name, err, want)
			}
		}
	}
}

// The server refuses a page token that it never gives, before it asks the
// source. One that it could give reaches the source, which is broken here.
func FuzzServer_pageToken(f *testing.F) {
	const maxAnswer = 100

	f.Add("2.1 42")
	f.Add("1.6 \x00")
	f.Add("2.1 \xff")
	f.Add("1.6 ")
	f.Add("3.0 42")
	f.Add("42")

	server := newServer(errBroken)

	f.Fuzz(func(t *testing.T, text string) {
		version, after, _ := strings.Cut(text, " ")
		valid := slices.Contains([]string{"1.6", "2.0.1", "2.1"}, version) &&
			after != "" && utf8.ValidString(after) &&
			!strings.Contains(after, "\x00")

		want := codes.InvalidArgument
		if valid || text == "" {
			want = codes.Internal
		}

		err := transactions(changed, text, zero)(t.Context(), server)
		if status.Code(err) != want {
			t.Errorf("%.*q: got %v, want %s", maxAnswer, text, err, want)
		}
	})
}

func TestServer_sourceFails(t *testing.T) {
	t.Parallel()

	ended, cancel := context.WithCancel(t.Context())
	cancel()

	server := newServer(errBroken)

	for name, ask := range map[string]ask{
		"state":        state(changed),
		"transaction":  transaction(changed, inBoth),
		"transactions": transactions(changed, "", zero),
		"variables":    variables(changed, ""),
	} {
		err := ask(t.Context(), server)
		if status.Code(err) != codes.Internal {
			t.Errorf("%s: got %v, want Internal", name, err)
		}

		err = ask(ended, server)
		if status.Code(err) != codes.Canceled {
			t.Errorf("%s: got %v, want Canceled", name, err)
		}
	}
}

// An engine can serve fewer versions.
func TestServer_versionWithoutSource(t *testing.T) {
	t.Parallel()

	server := data.NewServer(versions{changed: translate.OCPP21}, nil)

	for name, ask := range map[string]ask{
		"state":       state(changed),
		"transaction": transaction(changed, inBoth),
	} {
		err := ask(t.Context(), server)
		if status.Code(err) != codes.NotFound {
			t.Errorf("%s: got %v, want NotFound", name, err)
		}
	}
}
