package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/evcorehq/ocpp/postgres/gen"
	"github.com/evcorehq/ocpp/session"
	"github.com/evcorehq/ocppcore"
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

// inSession is inTransaction for a save that belongs to the session of
// [session.NewContext]. It returns [ocppcore.ErrConflict] when another instance
// saved or deleted that session since. Without a session in ctx, every save
// counts.
func (s scope) inSession(
	ctx context.Context,
	work func(scopedQueries) error,
) error {
	return s.inTransaction(ctx, func(queries scopedQueries) error {
		current, found := session.FromContext(ctx)
		if !found {
			return work(queries)
		}

		err := holdSession(ctx, queries, current)
		if err != nil {
			return err
		}

		return work(queries)
	})
}

// holdSession checks that the stored session is current, and keeps it so until
// the transaction ends.
func holdSession(
	ctx context.Context,
	queries scopedQueries,
	current ocppcore.Session,
) error {
	revision, err := queries.HoldSession(ctx, gen.HoldSessionParams{
		OperatorID: queries.operatorID, Identity: current.Identity,
	})
	if errors.Is(err, sql.ErrNoRows) {
		revision, err = notSaved, nil
	}

	if err != nil {
		return fmt.Errorf("postgres: hold session: %w", err)
	}

	if revision != current.Revision {
		return fmt.Errorf(wrapStation, current.Identity, ocppcore.ErrConflict)
	}

	return nil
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
