package postgres

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/evcorehq/ocpp/postgres/gen"
)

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
