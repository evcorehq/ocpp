//go:build !unit && !functional

package migrations

import (
	"context"
	"errors"
	"testing"

	"github.com/evcorehq/testkit/testdb"
	"github.com/jackc/pgx/v5/pgconn"
)

// lastVersion is the version of the last migration.
const lastVersion = 14

// checkViolation is the PostgreSQL error code of a CHECK constraint
// violation.
const checkViolation = "23514"

// The security profiles of the spec run from 0 (none) to 3.
const (
	noProfile       = 0
	highestProfile  = 3
	profileAbove    = 4
	negativeProfile = -1
	identity        = "CS001"
	key             = "cs001"
)

// The outcomes of an insert.
const (
	inserted = "inserted"
	refused  = "check violation"
)

const insertStation = "INSERT INTO station " +
	"(operator_id, identity_key, identity, security_profile) " +
	"SELECT operator_id, $1, $2, $3 FROM operator"

// Up on a database that has every migration applies nothing and fails
// nothing.
func TestUp_AgainChangesNothing(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	database := testdb.Pool(t)

	err := Up(ctx, database)
	if err != nil {
		t.Fatalf("Up: %v", err)
	}

	var (
		version int
		dirty   bool
	)

	err = database.QueryRowContext(ctx,
		"SELECT version, dirty FROM migration_ocpp",
	).Scan(&version, &dirty)
	if err != nil || version != lastVersion || dirty {
		t.Errorf("version %d, dirty %t (%v); want %d, not dirty",
			version, dirty, err, lastVersion)
	}
}

func TestUp_ClosedDatabase(t *testing.T) {
	t.Parallel()

	database := testdb.Pool(t)
	_ = database.Close()

	err := Up(context.Background(), database)
	if err == nil {
		t.Error("Up: no error on a closed database")
	}
}

func TestStation_Checks(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		key      string
		identity string
		want     string
		profile  int
	}{
		"lower case key":         {key, identity, inserted, noProfile},
		"key not lower identity": {identity, identity, refused, noProfile},
		"highest profile":        {key, key, inserted, highestProfile},
		"profile above 3":        {key, key, refused, profileAbove},
		"negative profile":       {key, key, refused, negativeProfile},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := testdb.Pool(t).ExecContext(context.Background(),
				insertStation, test.key, test.identity, test.profile)
			if got := outcome(err); got != test.want {
				t.Errorf("insert: %s, want %s", got, test.want)
			}
		})
	}
}

// outcome names the result of an insert: inserted, refused by a CHECK
// constraint, or the text of another error.
func outcome(err error) string {
	var pgErr *pgconn.PgError

	switch {
	case err == nil:
		return inserted
	case errors.As(err, &pgErr) && pgErr.Code == checkViolation:
		return refused
	default:
		return err.Error()
	}
}
