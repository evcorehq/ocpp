package data

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/evcorehq/ocpp16/chargepoint"
	"github.com/evcorehq/ocpp16/store"
	"github.com/evcorehq/ocpp16/transaction"
	types "github.com/evcorehq/ocpp16types"
	pb "github.com/evcorehq/ocppapi/ocpp16/data"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// The page sizes of ListTransactions.
const (
	noPageSize      = 0
	defaultPageSize = 100
	maxPageSize     = 1000
	// oneMore is the transaction that tells whether another page follows.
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
// what the Charge Points reported, so a second copy would add nothing.
type Reader interface {
	// ChargePoint returns the Charge Point with the identity, or an error
	// that wraps [store.ErrNotFound].
	ChargePoint(
		ctx context.Context,
		identity chargepoint.Identity,
	) (chargepoint.ChargePoint, error)
	// Transaction returns the transaction of the Charge Point with the
	// transactionId, or an error that wraps [store.ErrNotFound].
	Transaction(
		ctx context.Context,
		chargePoint chargepoint.Identity,
		transactionId types.Integer,
	) (transaction.Transaction, error)
	// Transactions returns the transactions of the Charge Point, the highest
	// transactionId first, and no more than limit. It starts below the
	// transactionId before, or with the highest one when before is nil. The
	// transactions may lack their meter values. It returns none, and no
	// error, when there is none.
	Transactions(
		ctx context.Context,
		chargePoint chargepoint.Identity,
		before *types.Integer,
		limit int,
	) ([]transaction.Transaction, error)
}

// Server is the DataService of OCPP 1.6.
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

// GetChargePoint returns what the Charge Point reported last.
func (s *Server) GetChargePoint(
	ctx context.Context,
	request *pb.GetChargePointRequest,
) (*pb.GetChargePointResponse, error) {
	if request.GetStationId() == "" {
		return nil, invalid(errStationId)
	}

	found, err := s.reader.ChargePoint(
		ctx, chargepoint.Identity(request.GetStationId()),
	)
	if err != nil {
		return nil, failure(ctx, err)
	}

	return &pb.GetChargePointResponse{ChargePoint: newChargePoint(found)}, nil
}

// GetTransaction returns one transaction, with its meter values.
func (s *Server) GetTransaction(
	ctx context.Context,
	request *pb.GetTransactionRequest,
) (*pb.GetTransactionResponse, error) {
	if request.GetStationId() == "" {
		return nil, invalid(errStationId)
	}

	transactionId, err := types.NewInteger(int(request.GetTransactionId()))
	if err != nil {
		// Unreachable: every int32 is an OCPP 1.6 integer.
		return nil, invalid(err)
	}

	found, err := s.reader.Transaction(
		ctx, chargepoint.Identity(request.GetStationId()), transactionId,
	)
	if err != nil {
		return nil, failure(ctx, err)
	}

	return &pb.GetTransactionResponse{Transaction: newTransaction(found)}, nil
}

// ListTransactions returns one page of transactions, without their meter
// values.
func (s *Server) ListTransactions(
	ctx context.Context,
	request *pb.ListTransactionsRequest,
) (*pb.ListTransactionsResponse, error) {
	before, size, err := page(request)
	if err != nil {
		return nil, invalid(err)
	}

	found, err := s.reader.Transactions(
		ctx, chargepoint.Identity(request.GetStationId()), before, size+oneMore,
	)
	if err != nil {
		return nil, failure(ctx, err)
	}

	next := ""

	if len(found) > size {
		found = found[:size]
		next = found[size-oneMore].TransactionId().String()
	}

	transactions := make([]*pb.Transaction, len(found))
	for index, listed := range found {
		transactions[index] = withoutMeterValues(newTransaction(listed))
	}

	return &pb.ListTransactionsResponse{
		Transactions: transactions, NextPageToken: next,
	}, nil
}

// page returns the transactionId below which the page of the request starts,
// or nil for the first page, and the size of the page. The token of a page is
// the last transactionId of the page before.
func page(request *pb.ListTransactionsRequest) (*types.Integer, int, error) {
	size := int(request.GetPageSize())

	switch {
	case request.GetStationId() == "":
		return nil, noPageSize, errStationId
	case size < noPageSize || size > maxPageSize:
		return nil, noPageSize, errPageSize
	case size == noPageSize:
		size = defaultPageSize
	default:
	}

	if request.GetPageToken() == "" {
		return nil, size, nil
	}

	last, err := strconv.Atoi(request.GetPageToken())
	if err != nil {
		return nil, noPageSize, errPageToken
	}

	before, err := types.NewInteger(last)
	if err != nil {
		return nil, noPageSize, errPageToken
	}

	return &before, size, nil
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
