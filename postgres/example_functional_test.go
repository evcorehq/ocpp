//go:build !unit && !integration

package postgres_test

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/evcorehq/ocpp/migrations"
	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/ocpp/postgres"
	"github.com/evcorehq/ocppcore/registry"
	_ "github.com/jackc/pgx/v5/stdlib" // the driver "pgx"
)

// databaseURL is the database of this example. Keep a password out of it: read
// it from PGPASSWORD or a password file.
const databaseURL = "postgres://ocpp@localhost:5432/ocpp"

// addStation adds a station to the default operator, on the tables that the
// migrations make.
func addStation(ctx context.Context, identity string) error {
	database, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return fmt.Errorf("open: %w", err)
	}

	defer func() { _ = database.Close() }()

	err = migrations.Up(ctx, database)
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	stations := postgres.NewStations(database, operator.DefaultID)

	err = stations.Create(ctx, registry.New(identity))
	if err != nil {
		return fmt.Errorf("create: %w", err)
	}

	return nil
}

// Add a station to the registry in PostgreSQL. This example has no output,
// because it needs a database.
func Example() {
	err := addStation(context.Background(), "CS001")
	if err != nil {
		fmt.Println(err)
	}
}
