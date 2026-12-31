package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/ocpp/postgres/gen"
)

// wrapOperator is the format of an error about one operator.
const wrapOperator = "postgres: operator %q: %w"

// Operators is the [operator.Store] on the table operator. Build it with
// [NewOperators]. It is safe for concurrent use.
type Operators struct {
	database *sql.DB
	queries  *gen.Queries
}

var _ operator.Store = (*Operators)(nil)

// NewOperators returns the store of the operators on database.
func NewOperators(database *sql.DB) *Operators {
	return &Operators{database: database, queries: gen.New(database)}
}

// Operator implements [operator.Store].
func (o *Operators) Operator(
	ctx context.Context,
	operatorID string,
) (operator.Operator, error) {
	row, err := o.queries.GetOperator(ctx, operatorID)

	return decodeOperator(operatorID, row, err)
}

// BySlug implements [operator.Store].
func (o *Operators) BySlug(
	ctx context.Context,
	slug operator.Slug,
) (operator.Operator, error) {
	row, err := o.queries.GetOperatorBySlug(ctx, string(slug))

	return decodeOperator(string(slug), gen.GetOperatorRow(row), err)
}

// ByToken implements [operator.Store].
func (o *Operators) ByToken(
	ctx context.Context,
	hash operator.TokenHash,
) (operator.Operator, error) {
	row, err := o.queries.GetOperatorByToken(ctx, hash[:])

	return decodeOperator("", gen.GetOperatorRow(row), err)
}

// Operators implements [operator.Store].
func (o *Operators) Operators(
	ctx context.Context,
	after operator.Slug,
	limit int,
) ([]operator.Operator, error) {
	rows, err := o.queries.ListOperators(ctx, gen.ListOperatorsParams{
		After: string(after),
		//nolint:gosec // min keeps it in range
		MaxOperators: int32(min(limit, math.MaxInt32)),
	})
	if err != nil {
		return nil, fmt.Errorf("postgres: list operators: %w", err)
	}

	found := make([]operator.Operator, len(rows))
	for index, row := range rows {
		found[index] = toOperator(gen.GetOperatorRow(row))
	}

	return found, nil
}

// OnNode returns the slugs of the operators with a station that has an open
// connection on the gateway node.
func (o *Operators) OnNode(
	ctx context.Context,
	gatewayID string,
) ([]string, error) {
	slugs, err := o.queries.ListOperatorsOf(ctx, gatewayID)
	if err != nil {
		return nil, fmt.Errorf("postgres: list operators of node: %w", err)
	}

	return slugs, nil
}

// Create implements [operator.Store].
func (o *Operators) Create(
	ctx context.Context,
	created operator.Operator,
	hash operator.TokenHash,
) error {
	added, err := o.queries.AddOperator(ctx, gen.AddOperatorParams{
		OperatorID:     created.ID,
		Name:           created.Name,
		Slug:           string(created.Slug),
		DeciderAddress: created.DeciderAddress,
		TokenHash:      hash[:],
	})
	if err != nil {
		return fmt.Errorf("postgres: add operator: %w", err)
	}

	if added == noRows {
		return fmt.Errorf(wrapOperator, created.Slug, operator.ErrSlugTaken)
	}

	return nil
}

// Rename implements [operator.Store].
func (o *Operators) Rename(
	ctx context.Context,
	operatorID, name string,
) (operator.Operator, error) {
	row, err := o.queries.SetOperatorName(ctx, gen.SetOperatorNameParams{
		Name: name, OperatorID: operatorID,
	})

	return decodeOperator(operatorID, gen.GetOperatorRow(row), err)
}

// SetDecider implements [operator.Store].
func (o *Operators) SetDecider(
	ctx context.Context,
	operatorID, address string,
) (operator.Operator, error) {
	row, err := o.queries.SetOperatorDecider(ctx, gen.SetOperatorDeciderParams{
		DeciderAddress: address, OperatorID: operatorID,
	})

	return decodeOperator(operatorID, gen.GetOperatorRow(row), err)
}

// SetToken implements [operator.Store].
func (o *Operators) SetToken(
	ctx context.Context,
	operatorID string,
	hash operator.TokenHash,
) error {
	changed, err := o.queries.SetOperatorToken(ctx, gen.SetOperatorTokenParams{
		TokenHash: hash[:], OperatorID: operatorID,
	})
	if err != nil {
		return operatorError(operatorID, err)
	}

	if changed == noRows {
		return fmt.Errorf(wrapOperator, operatorID, operator.ErrUnknown)
	}

	return nil
}

// Delete implements [operator.Store].
func (o *Operators) Delete(ctx context.Context, operatorID string) error {
	return inTransaction(ctx, o.database, func(queries *gen.Queries) error {
		// A new station waits for this lock, and then finds no operator.
		_, err := queries.LockOperator(ctx, operatorID)
		if err != nil {
			return operatorError(operatorID, err)
		}

		used, err := queries.HasStation(ctx, operatorID)
		if err != nil {
			return fmt.Errorf("postgres: find station: %w", err)
		}

		if used {
			return fmt.Errorf(wrapOperator, operatorID, operator.ErrHasStations)
		}

		return deleteOperator(ctx, queries, operatorID)
	})
}

// deleteOperator deletes the operator and its history.
func deleteOperator(
	ctx context.Context,
	queries *gen.Queries,
	operatorID string,
) error {
	err := queries.DeleteOperatorHistory(ctx, operatorID)
	if err != nil {
		return fmt.Errorf("postgres: delete operator history: %w", err)
	}

	_, err = queries.DeleteOperator(ctx, operatorID)
	if err != nil {
		return fmt.Errorf("postgres: delete operator: %w", err)
	}

	return nil
}

// decodeOperator returns the operator of row, or the error of its query. name
// tells which operator it is.
func decodeOperator(
	name string,
	row gen.GetOperatorRow,
	err error,
) (operator.Operator, error) {
	if err != nil {
		return operator.Operator{}, operatorError(name, err)
	}

	return toOperator(row), nil
}

func toOperator(row gen.GetOperatorRow) operator.Operator {
	return operator.Operator{
		ID:             row.OperatorID,
		Name:           row.Name,
		Slug:           operator.Slug(row.Slug),
		DeciderAddress: row.DeciderAddress,
	}
}

// operatorError returns the error of a query for one operator. No operator has
// a nul in its name.
func operatorError(name string, err error) error {
	if errors.Is(err, sql.ErrNoRows) || strings.Contains(name, nul) {
		return fmt.Errorf(wrapOperator, name, operator.ErrUnknown)
	}

	return fmt.Errorf("postgres: get operator: %w", err)
}
