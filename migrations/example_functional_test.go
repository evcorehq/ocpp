//go:build !unit && !integration

package migrations_test

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/evcorehq/ocpp/migrations"
	_ "github.com/jackc/pgx/v5/stdlib" // the driver "pgx"
)

// Make the tables, or bring them up to date. A second call changes nothing.
// This example has no output, because it needs a database.
func ExampleUp() {
	database, err := sql.Open("pgx", "postgres://ocpp@localhost:5432/ocpp")
	if err != nil {
		fmt.Println(err)

		return
	}

	defer func() { _ = database.Close() }()

	err = migrations.Up(context.Background(), database)
	if err != nil {
		fmt.Println(err)
	}
}
