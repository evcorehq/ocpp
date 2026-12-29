package data

import (
	"context"
	"errors"
	"fmt"

	"github.com/evcorehq/ocpp/grpcapi/data"
	"github.com/evcorehq/ocpp201/chargingstation"
	"github.com/evcorehq/ocpp201/devicemodel"
	"github.com/evcorehq/ocpp201/store"
	"github.com/evcorehq/ocpp201/transaction"
	"github.com/evcorehq/ocpp201j"
	types "github.com/evcorehq/ocpp201types"
	pb "github.com/evcorehq/ocppapi/data"
	own "github.com/evcorehq/ocppapi/ocpp201/data"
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

// Source is the [data.DeviceModel] of OCPP 2.0.1.
//
// A Source is safe for concurrent use when its Reader is.
type Source struct {
	reader Reader
}

var _ data.DeviceModel = (*Source)(nil)

// NewSource returns a Source that answers from reader.
func NewSource(reader Reader) *Source {
	return &Source{reader: reader}
}

// State implements [data.Source].
func (s *Source) State(
	ctx context.Context,
	stationID string,
) (*pb.GetStateResponse, error) {
	identity, err := ocpp201j.NewChargingStationIdentity(stationID)
	if err != nil {
		return nil, notFound(err)
	}

	found, err := s.reader.ChargingStation(ctx, identity)
	if err != nil {
		return nil, failure(err)
	}

	station, err := newChargingStation(found)
	if err != nil {
		return nil, failure(err)
	}

	return &pb.GetStateResponse{
		State: &pb.GetStateResponse_Ocpp201{Ocpp201: station},
	}, nil
}

// Transaction implements [data.Source].
func (s *Source) Transaction(
	ctx context.Context,
	stationID, transactionID string,
) (*pb.Transaction, error) {
	identity, err := ocpp201j.NewChargingStationIdentity(stationID)
	if err != nil {
		return nil, notFound(err)
	}

	id, err := types.NewIdentifierString36(transactionID)
	if err != nil {
		return nil, notFound(err)
	}

	found, err := s.reader.Transaction(ctx, identity, id)
	if err != nil {
		return nil, failure(err)
	}

	return answer(newTransaction(found))
}

// Transactions implements [data.Source]. The transactions have no Updated
// events.
func (s *Source) Transactions(
	ctx context.Context,
	stationID, before string,
	limit int,
) ([]*pb.Transaction, error) {
	identity, err := ocpp201j.NewChargingStationIdentity(stationID)
	if err != nil {
		// No station of OCPP 2.0.1 can have this identity.
		return nil, nil //nolint:nilerr // It has no transactions.
	}

	var last *types.IdentifierString36

	if before != "" {
		id, err := types.NewIdentifierString36(before)
		if err != nil {
			return nil, notFound(err)
		}

		last = &id
	}

	found, err := s.reader.Transactions(ctx, identity, last, limit)
	if err != nil {
		return nil, failure(err)
	}

	return convert(found, func(
		listed transaction.Transaction,
	) (*pb.Transaction, error) {
		return answer(newListedTransaction(listed))
	})
}

// Variables implements [data.DeviceModel].
func (s *Source) Variables(
	ctx context.Context,
	stationID, after string,
	limit int,
) ([]data.Variable, error) {
	identity, err := ocpp201j.NewChargingStationIdentity(stationID)
	if err != nil {
		// No station of OCPP 2.0.1 can have this identity.
		return nil, nil //nolint:nilerr // It has no device model.
	}

	found, err := s.reader.Variables(
		ctx, identity, devicemodel.Key(after), limit,
	)
	if err != nil {
		return nil, failure(err)
	}

	reports, err := newVariables(found)
	if err != nil {
		return nil, failure(err)
	}

	variables := make([]data.Variable, len(found))
	for index, report := range reports {
		variables[index] = data.Variable{
			Report: report, Key: string(devicemodel.KeyOf(found[index])),
		}
	}

	return variables, nil
}

// answer returns a transaction in the form of the API.
func answer(found *own.Transaction, err error) (*pb.Transaction, error) {
	if err != nil {
		return nil, failure(err)
	}

	return &pb.Transaction{
		Transaction: &pb.Transaction_Ocpp201{Ocpp201: found},
	}, nil
}

// notFound reports an id that nothing of OCPP 2.0.1 can have.
func notFound(err error) error {
	return fmt.Errorf("%w: %w", data.ErrNotFound, err)
}

// failure returns an error of the Reader as one of a Source.
func failure(err error) error {
	if errors.Is(err, store.ErrNotFound) {
		return notFound(err)
	}

	return fmt.Errorf("OCPP 2.0.1: %w", err)
}
