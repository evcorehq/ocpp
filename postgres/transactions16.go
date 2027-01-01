package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/evcorehq/ocpp/postgres/gen"
	"github.com/evcorehq/ocpp16/chargepoint"
	"github.com/evcorehq/ocpp16/events"
	"github.com/evcorehq/ocpp16/store"
	"github.com/evcorehq/ocpp16/transaction"
	"github.com/evcorehq/ocpp16messages/metervalues"
	"github.com/evcorehq/ocpp16messages/starttransaction"
	"github.com/evcorehq/ocpp16messages/stoptransaction"
	types "github.com/evcorehq/ocpp16types"
	"github.com/evcorehq/ocppcore/engine"
)

// NextTransactionId implements [github.com/evcorehq/ocpp16/store.Transactions]:
// 1 for the first transaction of the database, then higher ids. An id is never
// given again, also when its transaction was not saved, so there can be gaps.
func (s *Store16) NextTransactionId(
	ctx context.Context,
) (types.Integer, error) {
	next, err := s.queries().NextTransactionId(ctx)
	if err != nil {
		return types.Integer{}, fmt.Errorf(
			"postgres: next transactionId: %w", err,
		)
	}

	transactionId, err := types.NewInteger(int(next))
	if err != nil {
		return types.Integer{}, fmt.Errorf(
			"postgres: next transactionId: %w", err,
		)
	}

	return transactionId, nil
}

// Transaction implements [github.com/evcorehq/ocpp16/store.Transactions].
func (s *Store16) Transaction(
	ctx context.Context,
	chargePoint chargepoint.Identity,
	transactionId types.Integer,
) (transaction.Transaction, error) {
	if strings.Contains(string(chargePoint), nul) {
		return transaction.Transaction{}, errNoTransaction(
			chargePoint, transactionId,
		)
	}

	queries := s.queries()

	row, err := queries.GetTransaction(ctx, gen.GetTransactionParams{
		OperatorID:    queries.operatorID,
		Identity:      string(chargePoint),
		Subprotocol:   engine.OCPP16,
		TransactionID: transactionId.String(),
	})
	if errors.Is(err, sql.ErrNoRows) {
		return transaction.Transaction{}, errNoTransaction(
			chargePoint, transactionId,
		)
	}

	if err != nil {
		return transaction.Transaction{}, fmt.Errorf(
			"postgres: get transaction: %w", err,
		)
	}

	loaded, err := startedTransaction(row)
	if err != nil {
		return transaction.Transaction{}, err
	}

	loaded, err = withRecordedValues(ctx, queries, loaded)
	if err != nil {
		return transaction.Transaction{}, err
	}

	return withStop(loaded, row.StopRequest)
}

func errNoTransaction(
	chargePoint chargepoint.Identity,
	transactionId types.Integer,
) error {
	return fmt.Errorf("postgres: transaction %s of charge point %q: %w",
		transactionId, chargePoint, store.ErrNotFound)
}

// Transactions implements the Reader of the Data API: the transactions of
// chargePoint below the transactionId before, the highest first, without
// their meter values.
func (s *Store16) Transactions(
	ctx context.Context,
	chargePoint chargepoint.Identity,
	before *types.Integer,
	limit int,
) ([]transaction.Transaction, error) {
	if strings.Contains(string(chargePoint), nul) {
		return nil, nil
	}

	var bound string
	if before != nil {
		bound = before.String()
	}

	rows, err := s.queries().ListTransactions(
		ctx, gen.ListTransactionsParams{
			OperatorID:  s.operatorID,
			Identity:    string(chargePoint),
			Subprotocol: engine.OCPP16,
			Before:      bound,
			MaxCount:    int32(limit), //nolint:gosec // a page size
		},
	)
	if err != nil {
		return nil, fmt.Errorf("postgres: list transactions: %w", err)
	}

	return listedTransactions(rows)
}

func listedTransactions(
	rows []gen.ListTransactionsRow,
) ([]transaction.Transaction, error) {
	var found []transaction.Transaction

	for _, row := range rows {
		started, err := startedTransaction(gen.GetTransactionRow(row))
		if err != nil {
			return nil, err
		}

		loaded, err := withStop(started, row.StopRequest)
		if err != nil {
			return nil, err
		}

		found = append(found, loaded)
	}

	return found, nil
}

// SaveTransaction implements [github.com/evcorehq/ocpp16/store.Transactions].
// The meter values of a transaction only grow, so it adds the ones that are not
// stored yet. A message of [WithMessage] that is saved already changes nothing.
func (s *Store16) SaveTransaction(
	ctx context.Context,
	saved transaction.Transaction,
	records ...events.Record,
) error {
	row, err := toTransactionRow(s.operatorID, saved)
	if err != nil {
		return err
	}

	added, err := storedEvents(records, encodeEvent16)
	if err != nil {
		return err
	}

	return s.inSession(ctx, func(queries scopedQueries) error {
		again, err := hasEvents(ctx, queries, added)
		if err != nil || again {
			return err
		}

		err = putTransaction(ctx, queries, row, saved)
		if err != nil {
			return err
		}

		return addEvents(ctx, queries, added)
	})
}

// putTransaction writes the row of saved, and its new meter values.
func putTransaction(
	ctx context.Context,
	queries scopedQueries,
	row gen.PutTransactionParams,
	saved transaction.Transaction,
) error {
	err := queries.PutTransaction(ctx, row)
	if err != nil {
		return fmt.Errorf("postgres: put transaction: %w", err)
	}

	return addMeterValues(ctx, queries, saved)
}

// toTransactionRow returns the row of saved.
func toTransactionRow(
	operatorID string,
	saved transaction.Transaction,
) (gen.PutTransactionParams, error) {
	stop := json.RawMessage(noMessage)

	if request, stopped := saved.StopRequest(); stopped {
		encoded, err := encode16(request)
		if err != nil {
			return gen.PutTransactionParams{}, err
		}

		stop = encoded
	}

	request, requestErr := encode16(saved.StartRequest())
	response, responseErr := encode16(saved.StartResponse())

	err := errors.Join(requestErr, responseErr)
	if err != nil {
		return gen.PutTransactionParams{}, err
	}

	return gen.PutTransactionParams{
		OperatorID:    operatorID,
		Identity:      string(saved.ChargePoint()),
		Subprotocol:   engine.OCPP16,
		TransactionID: saved.TransactionId().String(),
		StartRequest:  request,
		StartResponse: response,
		StopRequest:   stop,
	}, nil
}

// addMeterValues stores the meter values of saved that come after the
// stored ones.
func addMeterValues(
	ctx context.Context,
	queries scopedQueries,
	saved transaction.Transaction,
) error {
	stored, err := queries.CountTransactionMeterValues(
		ctx, gen.CountTransactionMeterValuesParams{
			OperatorID:    queries.operatorID,
			Identity:      string(saved.ChargePoint()),
			Subprotocol:   engine.OCPP16,
			TransactionID: saved.TransactionId().String(),
		},
	)
	if err != nil {
		return fmt.Errorf("postgres: count meter values: %w", err)
	}

	for position, value := range saved.MeterValues() {
		if int64(position) < stored {
			continue
		}

		err = addMeterValue(ctx, queries, saved, position, value)
		if err != nil {
			return err
		}
	}

	return nil
}

// addMeterValue stores the meter value of saved at position.
func addMeterValue(
	ctx context.Context,
	queries scopedQueries,
	saved transaction.Transaction,
	position int,
	value types.MeterValue,
) error {
	transactionId := saved.TransactionId()

	request, err := encodeMeterValue16(
		saved.StartRequest().ConnectorId(), &transactionId, value,
	)
	if err != nil {
		return err
	}

	err = queries.AddTransactionMeterValue(
		ctx, gen.AddTransactionMeterValueParams{
			OperatorID:    queries.operatorID,
			Identity:      string(saved.ChargePoint()),
			Subprotocol:   engine.OCPP16,
			TransactionID: transactionId.String(),
			Position:      int32(position), //nolint:gosec // an index
			Request:       request,
		},
	)
	if err != nil {
		return fmt.Errorf("postgres: add meter value: %w", err)
	}

	return nil
}

// startedTransaction returns the transaction of row as it started.
func startedTransaction(
	row gen.GetTransactionRow,
) (transaction.Transaction, error) {
	request, requestErr := decode16[starttransaction.Req](row.StartRequest)
	response, responseErr := decode16[starttransaction.Conf](row.StartResponse)

	err := errors.Join(requestErr, responseErr)
	if err != nil {
		return transaction.Transaction{}, err
	}

	started, _ := transaction.Start(
		chargepoint.Identity(row.Identity), request, response,
	)

	return started, nil
}

// withRecordedValues returns running with its stored meter values.
func withRecordedValues(
	ctx context.Context,
	queries scopedQueries,
	running transaction.Transaction,
) (transaction.Transaction, error) {
	rows, err := queries.ListTransactionMeterValues(
		ctx, gen.ListTransactionMeterValuesParams{
			OperatorID:    queries.operatorID,
			Identity:      string(running.ChargePoint()),
			Subprotocol:   engine.OCPP16,
			TransactionID: running.TransactionId().String(),
		},
	)
	if err != nil {
		return transaction.Transaction{}, fmt.Errorf(
			"postgres: list meter values: %w", err,
		)
	}

	requests, err := decodeAll16[metervalues.Req](rows)
	if err != nil || len(requests) == empty {
		return running, err
	}

	all, err := joined(running, requests)
	if err != nil {
		return transaction.Transaction{}, err
	}

	running, _, err = running.RecordMeterValues(all)
	if err != nil {
		return transaction.Transaction{}, fmt.Errorf(wrapMeterValues, err)
	}

	return running, nil
}

// wrapMeterValues is the format of the errors of stored meter values.
const wrapMeterValues = "postgres: meter values: %w"

// joined returns one request with the meter values of all requests of running.
// Each call of RecordMeterValues copies the values before it, so one call for
// each request would cost the square of their number.
func joined(
	running transaction.Transaction,
	requests []metervalues.Req,
) (metervalues.Req, error) {
	values := make([]types.MeterValue, noRows, len(requests))

	for _, request := range requests {
		// This checks the transactionId, which the joined request no longer
		// has from each one.
		_, _, err := running.RecordMeterValues(request)
		if err != nil {
			return metervalues.Req{}, fmt.Errorf(wrapMeterValues, err)
		}

		values = append(values, request.MeterValue()...)
	}

	transactionId := running.TransactionId()

	all, err := metervalues.NewReq(metervalues.ReqFields{
		ConnectorId:   running.StartRequest().ConnectorId(),
		TransactionId: &transactionId,
		MeterValue:    values,
	})
	if err != nil {
		return metervalues.Req{}, fmt.Errorf(wrapMeterValues, err)
	}

	return all, nil
}

// withStop returns running with its stored StopTransaction.req, if any.
func withStop(
	running transaction.Transaction,
	stop json.RawMessage,
) (transaction.Transaction, error) {
	if string(stop) == noMessage {
		return running, nil
	}

	request, err := decode16[stoptransaction.Req](stop)
	if err != nil {
		return transaction.Transaction{}, err
	}

	// The aggregate does not keep the response, so an empty one does.
	response, err := stoptransaction.NewConf(
		stoptransaction.ConfFields{IdTagInfo: nil},
	)
	if err != nil {
		return transaction.Transaction{}, fmt.Errorf("postgres: stop: %w", err)
	}

	stopped, _, err := running.Stop(request, response)
	if err != nil {
		return transaction.Transaction{}, fmt.Errorf(
			"postgres: stop: %w", err,
		)
	}

	return stopped, nil
}
