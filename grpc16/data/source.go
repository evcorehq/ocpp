package data

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/evcorehq/ocpp/grpcapi/data"
	"github.com/evcorehq/ocpp16/chargepoint"
	"github.com/evcorehq/ocpp16/store"
	"github.com/evcorehq/ocpp16/transaction"
	types "github.com/evcorehq/ocpp16types"
	pb "github.com/evcorehq/ocppapi/data"
	own "github.com/evcorehq/ocppapi/ocpp16/data"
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

// Source is the [data.Source] of OCPP 1.6.
//
// A Source is safe for concurrent use when its Reader is.
type Source struct {
	reader Reader
}

var _ data.Source = (*Source)(nil)

// NewSource returns a Source that answers from reader.
func NewSource(reader Reader) *Source {
	return &Source{reader: reader}
}

// State implements [data.Source].
func (s *Source) State(
	ctx context.Context,
	stationID string,
) (*pb.GetStateResponse, error) {
	found, err := s.reader.ChargePoint(ctx, chargepoint.Identity(stationID))
	if err != nil {
		return nil, failure(err)
	}

	return &pb.GetStateResponse{
		State: &pb.GetStateResponse_Ocpp16{Ocpp16: newChargePoint(found)},
	}, nil
}

// Transaction implements [data.Source].
func (s *Source) Transaction(
	ctx context.Context,
	stationID, transactionID string,
) (*pb.Transaction, error) {
	number, err := integer(transactionID)
	if err != nil {
		return nil, err
	}

	found, err := s.reader.Transaction(
		ctx, chargepoint.Identity(stationID), number,
	)
	if err != nil {
		return nil, failure(err)
	}

	return answer(newTransaction(found)), nil
}

// Transactions implements [data.Source]. The transactions have no meter values.
func (s *Source) Transactions(
	ctx context.Context,
	stationID, before string,
	limit int,
) ([]*pb.Transaction, error) {
	var last *types.Integer

	if before != "" {
		id, err := integer(before)
		if err != nil {
			return nil, err
		}

		last = &id
	}

	found, err := s.reader.Transactions(
		ctx, chargepoint.Identity(stationID), last, limit,
	)
	if err != nil {
		return nil, failure(err)
	}

	transactions := make([]*pb.Transaction, len(found))
	for index, listed := range found {
		transactions[index] = answer(
			withoutMeterValues(newTransaction(listed)),
		)
	}

	return transactions, nil
}

// integer returns the transactionId in a text. Every transactionId of OCPP 1.6
// is an integer (section 6.46).
func integer(text string) (types.Integer, error) {
	number, err := strconv.Atoi(text)
	if err != nil {
		return types.Integer{}, notFound(err)
	}

	parsed, err := types.NewInteger(number)
	if err != nil {
		return types.Integer{}, notFound(err)
	}

	if parsed.String() != text {
		// Another text for the same number, such as "007".
		return types.Integer{}, data.ErrNotFound
	}

	return parsed, nil
}

// answer returns a transaction in the form of the API.
func answer(found *own.Transaction) *pb.Transaction {
	return &pb.Transaction{
		Transaction: &pb.Transaction_Ocpp16{Ocpp16: found},
	}
}

// notFound reports an id that nothing of OCPP 1.6 can have.
func notFound(err error) error {
	return fmt.Errorf("%w: %w", data.ErrNotFound, err)
}

// failure returns an error of the Reader as one of a Source.
func failure(err error) error {
	if errors.Is(err, store.ErrNotFound) {
		return notFound(err)
	}

	return fmt.Errorf("OCPP 1.6: %w", err)
}
