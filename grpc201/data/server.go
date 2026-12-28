package data

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/evcorehq/ocpp201/chargingstation"
	"github.com/evcorehq/ocpp201/devicemodel"
	"github.com/evcorehq/ocpp201/store"
	"github.com/evcorehq/ocpp201/transaction"
	"github.com/evcorehq/ocpp201j"
	types "github.com/evcorehq/ocpp201types"
	pb "github.com/evcorehq/ocppapi/ocpp201/data"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// The page sizes of the lists.
const (
	noPageSize      = 0
	defaultPageSize = 100
	maxPageSize     = 1000
	// oneMore is the item that tells whether another page follows.
	oneMore = 1
)

var (
	errStationId = errors.New("station_id: must not be empty")
	errPageSize  = errors.New("page_size: must be 0 to 1000")
	errPageToken = errors.New("page_token: not from this API")
)

// Reader reads the state that the engine stored. Package memstore implements
// it in memory; the core implements it on the tables of its database.
//
// Proposal: the read models are the stored messages themselves. They hold
// what the Charging Stations reported, so a second copy would add nothing.
type Reader interface {
	// ChargingStation returns the Charging Station with the identity, or an
	// error that wraps [store.ErrNotFound].
	ChargingStation(
		ctx context.Context,
		identity ocpp201j.ChargingStationIdentity,
	) (chargingstation.ChargingStation, error)
	// Transaction returns the transaction of the Charging Station with all
	// its events, or an error that wraps [store.ErrNotFound].
	Transaction(
		ctx context.Context,
		station ocpp201j.ChargingStationIdentity,
		transactionId types.IdentifierString36,
	) (transaction.Transaction, error)
	// Transactions returns the transactions of the Charging Station that the
	// CSMS heard of before the transaction with the id before, the newest
	// first, and no more than limit. A nil before starts with the newest
	// one. An unknown before gives an error that wraps [store.ErrNotFound].
	// The transactions may lack their Updated events.
	Transactions(
		ctx context.Context,
		station ocpp201j.ChargingStationIdentity,
		before *types.IdentifierString36,
		limit int,
	) ([]transaction.Transaction, error)
	// Variables returns the device model of the Charging Station in the order
	// of the keys: the reports after the key, and no more than limit. An
	// empty key starts with the first one. It returns none, and no error,
	// when the Charging Station reported none.
	Variables(
		ctx context.Context,
		station ocpp201j.ChargingStationIdentity,
		after devicemodel.Key,
		limit int,
	) ([]types.ReportDataType, error)
}

// Server is the DataService of OCPP 2.0.1.
//
// A Server is safe for concurrent use when its Reader is.
type Server struct {
	pb.UnimplementedDataServiceServer

	reader Reader
}

// NewServer returns a Server that answers from reader. Register it with
// pb.RegisterDataServiceServer.
func NewServer(reader Reader) *Server {
	return &Server{
		UnimplementedDataServiceServer: pb.UnimplementedDataServiceServer{},
		reader:                         reader,
	}
}

// GetChargingStation returns what the Charging Station reported last.
func (s *Server) GetChargingStation(
	ctx context.Context,
	request *pb.GetChargingStationRequest,
) (*pb.GetChargingStationResponse, error) {
	identity, err := identityOf(request.GetStationId())
	if err != nil {
		return nil, invalid(err)
	}

	found, err := s.reader.ChargingStation(ctx, identity)
	if err != nil {
		return nil, failure(ctx, err)
	}

	station, err := newChargingStation(found)
	if err != nil {
		return nil, failure(ctx, err)
	}

	return &pb.GetChargingStationResponse{ChargingStation: station}, nil
}

// GetTransaction returns one transaction, with all its events.
func (s *Server) GetTransaction(
	ctx context.Context,
	request *pb.GetTransactionRequest,
) (*pb.GetTransactionResponse, error) {
	identity, err := identityOf(request.GetStationId())
	if err != nil {
		return nil, invalid(err)
	}

	transactionId, err := types.NewIdentifierString36(
		request.GetTransactionId(),
	)
	if err != nil {
		return nil, invalid(fmt.Errorf("transaction_id: %w", err))
	}

	found, err := s.reader.Transaction(ctx, identity, transactionId)
	if err != nil {
		return nil, failure(ctx, err)
	}

	answer, err := newTransaction(found)
	if err != nil {
		return nil, failure(ctx, err)
	}

	return &pb.GetTransactionResponse{Transaction: answer}, nil
}

// ListTransactions returns one page of transactions, without their Updated
// events.
func (s *Server) ListTransactions(
	ctx context.Context,
	request *pb.ListTransactionsRequest,
) (*pb.ListTransactionsResponse, error) {
	asked, err := newPage(request)
	if err != nil {
		return nil, invalid(err)
	}

	before, err := lastTransaction(asked.token)
	if err != nil {
		return nil, invalid(err)
	}

	found, err := s.reader.Transactions(
		ctx, asked.identity, before, asked.size+oneMore,
	)
	if before != nil && errors.Is(err, store.ErrNotFound) {
		return nil, invalid(errPageToken)
	}

	if err != nil {
		return nil, failure(ctx, err)
	}

	found, last := cut(found, asked.size)
	response := &pb.ListTransactionsResponse{
		Transactions: nil, NextPageToken: "",
	}

	if last != nil {
		response.NextPageToken = encodeToken(last.TransactionId().Value())
	}

	response.Transactions, err = convert(found, newListedTransaction)
	if err != nil {
		return nil, failure(ctx, err)
	}

	return response, nil
}

// ListVariables returns one page of the device model.
func (s *Server) ListVariables(
	ctx context.Context,
	request *pb.ListVariablesRequest,
) (*pb.ListVariablesResponse, error) {
	asked, err := newPage(request)
	if err != nil {
		return nil, invalid(err)
	}

	found, err := s.reader.Variables(
		ctx, asked.identity, devicemodel.Key(asked.token), asked.size+oneMore,
	)
	if err != nil {
		return nil, failure(ctx, err)
	}

	found, last := cut(found, asked.size)
	response := &pb.ListVariablesResponse{Variables: nil, NextPageToken: ""}

	if last != nil {
		response.NextPageToken = encodeToken(string(devicemodel.KeyOf(*last)))
	}

	response.Variables, err = newVariables(found)
	if err != nil {
		return nil, failure(ctx, err)
	}

	return response, nil
}

// page is what a list request asks for.
type page struct {
	identity ocpp201j.ChargingStationIdentity
	// token names the last item of the page before. It is empty for the
	// first page.
	token string
	size  int
}

// listRequest is a request for a page of a list.
type listRequest interface {
	GetStationId() string
	GetPageSize() int32
	GetPageToken() string
}

func newPage(request listRequest) (page, error) {
	identity, err := identityOf(request.GetStationId())
	if err != nil {
		return page{}, err
	}

	size := int(request.GetPageSize())
	if size < noPageSize || size > maxPageSize {
		return page{}, errPageSize
	}

	if size == noPageSize {
		size = defaultPageSize
	}

	token, err := base64.RawURLEncoding.DecodeString(request.GetPageToken())
	if err != nil {
		return page{}, errPageToken
	}

	return page{identity: identity, token: string(token), size: size}, nil
}

func encodeToken(last string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(last))
}

// lastTransaction returns the transactionId in a page token, or nil for the
// first page.
func lastTransaction(token string) (*types.IdentifierString36, error) {
	if token == "" {
		return nil, nil //nolint:nilnil // The first page has no last item.
	}

	transactionId, err := types.NewIdentifierString36(token)
	if err != nil {
		return nil, errPageToken
	}

	return &transactionId, nil
}

// cut returns the first size items, and the last of them when more follow.
func cut[T any](found []T, size int) ([]T, *T) {
	if len(found) <= size {
		return found, nil
	}

	return found[:size], &found[size-oneMore]
}

func identityOf(stationId string) (ocpp201j.ChargingStationIdentity, error) {
	if stationId == "" {
		return ocpp201j.ChargingStationIdentity{}, errStationId
	}

	identity, err := ocpp201j.NewChargingStationIdentity(stationId)
	if err != nil {
		return identity, fmt.Errorf("station_id: %w", err)
	}

	return identity, nil
}

// invalid returns the status of a request that breaks a rule of the API.
func invalid(err error) error {
	return status.Error(codes.InvalidArgument, err.Error())
}

// failure returns the status of an error of the reader.
func failure(ctx context.Context, err error) error {
	switch {
	case ctx.Err() != nil:
		return status.FromContextError(ctx.Err()).Err()
	case errors.Is(err, store.ErrNotFound):
		return status.Error(codes.NotFound, err.Error())
	default:
		return status.Error(codes.Internal, fmt.Sprintf("data: %v", err))
	}
}
