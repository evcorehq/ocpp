package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/evcorehq/ocpp/postgres/gen"
	"github.com/evcorehq/ocpp21/events"
	"github.com/evcorehq/ocpp21/store"
	"github.com/evcorehq/ocpp21/transaction"
	"github.com/evcorehq/ocpp21j"
	"github.com/evcorehq/ocpp21messages/transactionevent"
	types "github.com/evcorehq/ocpp21types"
	"github.com/evcorehq/ocppcore/engine"
)

// SaveTransactionEvent implements [github.com/evcorehq/ocpp21/store.Store].
func (s *Store21) SaveTransactionEvent(
	ctx context.Context,
	station ocpp21j.ChargingStationIdentity,
	event transactionevent.Request,
	saved ...events.Record,
) error {
	request, err := encode21(event)
	if err != nil {
		return err
	}

	row := gen.PutTransactionEventsParams{
		OperatorID:    s.operatorID,
		Identity:      station.Value(),
		Subprotocol:   engine.OCPP21,
		TransactionID: event.TransactionInfo().TransactionId().Value(),
		StartRequest:  json.RawMessage(noMessage),
		StopRequest:   json.RawMessage(noMessage),
	}

	switch event.EventType() {
	case types.TransactionEventEnumTypeStarted:
		row.StartRequest = request
	case types.TransactionEventEnumTypeEnded:
		row.StopRequest = request
	case types.TransactionEventEnumTypeUpdated:
		fallthrough
	default:
		// putUpdated21 saves an Updated event in its own table.
	}

	added, err := storedEvents(saved, encodeEvent21)
	if err != nil {
		return err
	}

	return s.inSession(ctx, func(queries scopedQueries) error {
		position, err := queries.PutTransactionEvents(ctx, row)
		if err != nil {
			return fmt.Errorf("postgres: put transaction: %w", err)
		}

		err = putUpdated21(ctx, queries, event, gen.PutUpdatedEventParams{
			TransactionPosition: position,
			SeqNo:               event.SeqNo().Value(),
			Request:             request,
		})
		if err != nil {
			return err
		}

		return addEvents(ctx, queries, added)
	})
}

// putUpdated21 saves the row of event when it is an Updated event.
func putUpdated21(
	ctx context.Context,
	queries scopedQueries,
	event transactionevent.Request,
	updated gen.PutUpdatedEventParams,
) error {
	if event.EventType() != types.TransactionEventEnumTypeUpdated {
		return nil
	}

	err := queries.PutUpdatedEvent(ctx, updated)
	if err != nil {
		return fmt.Errorf("postgres: put transaction event: %w", err)
	}

	return nil
}

// Transaction implements the Reader of the Data API.
func (s *Store21) Transaction(
	ctx context.Context,
	station ocpp21j.ChargingStationIdentity,
	transactionId types.IdentifierString36,
) (transaction.Transaction, error) {
	queries := s.queries()

	row, err := getTransaction21(ctx, queries, station, transactionId)
	if err != nil {
		return transaction.Transaction{}, err
	}

	found, err := fromTransactionRow21(gen.ListNewestTransactionsRow{
		Position:      row.Position,
		Identity:      row.Identity,
		TransactionID: row.TransactionID,
		StartRequest:  row.StartRequest,
		StopRequest:   row.StopRequest,
	})
	if err != nil {
		return transaction.Transaction{}, err
	}

	updated, err := queries.ListUpdatedEvents(ctx, row.Position)
	if err != nil {
		return transaction.Transaction{}, fmt.Errorf(
			"postgres: list transaction events: %w", err,
		)
	}

	return withEvents21(found, updated...)
}

// Transactions implements the Reader of the Data API: the transactions that
// the CSMS heard of before the transaction with the id before, the newest
// first, without their Updated events.
func (s *Store21) Transactions(
	ctx context.Context,
	station ocpp21j.ChargingStationIdentity,
	before *types.IdentifierString36,
	limit int,
) ([]transaction.Transaction, error) {
	queries := s.queries()

	bound := int64(newestTransaction)

	if before != nil {
		last, err := getTransaction21(ctx, queries, station, *before)
		if err != nil {
			return nil, err
		}

		bound = last.Position
	}

	rows, err := queries.ListNewestTransactions(
		ctx, gen.ListNewestTransactionsParams{
			OperatorID:  queries.operatorID,
			Identity:    station.Value(),
			Subprotocol: engine.OCPP21,
			Before:      bound,
			MaxCount:    int32(limit), //nolint:gosec // a page size
		},
	)
	if err != nil {
		return nil, fmt.Errorf("postgres: list transactions: %w", err)
	}

	found := make([]transaction.Transaction, len(rows))

	for index, row := range rows {
		found[index], err = fromTransactionRow21(row)
		if err != nil {
			return nil, err
		}
	}

	return found, nil
}

func getTransaction21(
	ctx context.Context,
	queries scopedQueries,
	station ocpp21j.ChargingStationIdentity,
	transactionId types.IdentifierString36,
) (gen.GetTransactionRow, error) {
	row, err := queries.GetTransaction(ctx, gen.GetTransactionParams{
		OperatorID:    queries.operatorID,
		Identity:      station.Value(),
		Subprotocol:   engine.OCPP21,
		TransactionID: transactionId.Value(),
	})
	if errors.Is(err, sql.ErrNoRows) {
		return row, fmt.Errorf(
			"postgres: transaction %q of charging station %q: %w",
			transactionId, station, store.ErrNotFound,
		)
	}

	if err != nil {
		return row, fmt.Errorf("postgres: get transaction: %w", err)
	}

	return row, nil
}

// fromTransactionRow21 returns the transaction of row without its Updated
// events.
func fromTransactionRow21(
	row gen.ListNewestTransactionsRow,
) (transaction.Transaction, error) {
	identity, identityErr := ocpp21j.NewChargingStationIdentity(row.Identity)
	transactionId, idErr := types.NewIdentifierString36(row.TransactionID)

	err := errors.Join(identityErr, idErr)
	if err != nil {
		return transaction.Transaction{}, fmt.Errorf(
			"postgres: transaction: %w", err,
		)
	}

	return withEvents21(
		transaction.New(identity, transactionId),
		row.StartRequest, row.StopRequest,
	)
}

// withEvents21 returns current with the stored events. It passes over JSON
// null: an event that the CSMS has not received.
func withEvents21(
	current transaction.Transaction,
	stored ...json.RawMessage,
) (transaction.Transaction, error) {
	for _, payload := range stored {
		if string(payload) == noMessage {
			continue
		}

		event, err := decode21[transactionevent.Request](payload)
		if err != nil {
			return transaction.Transaction{}, err
		}

		current = current.Record(event)
	}

	return current, nil
}
