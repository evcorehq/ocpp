package postgres

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/evcorehq/ocpp/postgres/gen"
)

// nul is the character U+0000. PostgreSQL text refuses it.
const nul = "\x00"

// scope is the database with the id of the operator whose rows a store reads
// and writes.
type scope struct {
	database   *sql.DB
	operatorID string
}

// queries returns the queries of the operator outside a transaction.
func (s scope) queries() scopedQueries {
	return scopedQueries{
		Queries: gen.New(s.database), operatorID: s.operatorID,
	}
}

// scopedQueries is the queries with the id of the operator that they need.
type scopedQueries struct {
	*gen.Queries

	operatorID string
}

// inTransaction runs work in one transaction, and commits it when work
// returns nil.
func (s scope) inTransaction(
	ctx context.Context,
	work func(scopedQueries) error,
) error {
	return inTransaction(ctx, s.database, func(queries *gen.Queries) error {
		return work(scopedQueries{
			Queries: queries, operatorID: s.operatorID,
		})
	})
}

// inTransaction runs work in one transaction, and commits it when work
// returns nil.
func inTransaction(
	ctx context.Context,
	database *sql.DB,
	work func(*gen.Queries) error,
) error {
	transaction, err := database.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("postgres: begin: %w", err)
	}

	defer transaction.Rollback() //nolint:errcheck // no-op after Commit

	err = work(gen.New(transaction))
	if err != nil {
		return err
	}

	err = transaction.Commit()
	if err != nil {
		return fmt.Errorf("postgres: commit: %w", err)
	}

	return nil
}
