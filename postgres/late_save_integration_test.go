//go:build !unit && !functional

package postgres_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/ocpp/postgres"
	"github.com/evcorehq/ocpp/session"
	"github.com/evcorehq/ocpp16/chargepoint"
	"github.com/evcorehq/ocpp16/transaction"
	"github.com/evcorehq/ocpp16messages/bootnotification"
	"github.com/evcorehq/ocpp16messages/starttransaction"
	"github.com/evcorehq/ocpp16messages/statusnotification"
	types "github.com/evcorehq/ocpp16types"
	"github.com/evcorehq/ocppcore"
	"github.com/evcorehq/ocppcore/registry"
	"github.com/evcorehq/testkit/testdb"
)

// booted returns station after a boot with the given answer.
func booted(
	t *testing.T, station chargepoint.ChargePoint, answer string,
) chargepoint.ChargePoint {
	t.Helper()

	station, _, err := station.Boot(
		message[bootnotification.Req](t, bootReq),
		message[bootnotification.Conf](t, answer),
	)
	check(t, err)

	return station
}

// A core that lost the station (docs/adr/0043 section 1) saves what it loaded
// before. That does not undo the registration that another core saved since
// (OCPP 1.6 section 4.2).
func TestStore16_LateSaveKeepsTheRegistration(t *testing.T) {
	t.Parallel()

	database := testdb.Pool(t)
	kept := postgres.NewStore16(database, operator.DefaultID)
	sessions := postgres.NewSessions(database, operator.DefaultID)
	opened := saveSession(t, sessions, emptySession(connectionOne))
	slow := session.NewContext(t.Context(), opened)

	check(t, kept.SaveChargePoint(slow, booted(t, chargepoint.New(identity),
		`{"currentTime":"2026-12-21T10:00:00Z","interval":300,`+
			`"status":"Pending"}`)))

	loaded, err := kept.ChargePoint(slow, identity)
	check(t, err)

	// Another core accepts the station while the first one hangs.
	opened = saveSession(t, sessions, opened)
	next := session.NewContext(t.Context(), opened)
	check(t, kept.SaveChargePoint(next, booted(t, loaded, bootConf)))

	late, _ := loaded.ReportStatus(
		message[statusnotification.Req](t, statusCharger), received(t),
	)
	wantError(t, kept.SaveChargePoint(slow, late), ocppcore.ErrConflict)

	got, err := kept.ChargePoint(next, identity)
	check(t, err)

	if got.RegistrationStatus() != types.RegistrationStatusAccepted {
		t.Errorf("status = %s, want Accepted", got.RegistrationStatus())
	}
}

// A save and a change of the session by another core go one after the other. So
// the session can't change between the check of its revision and the commit.
func TestStore16_SaveHoldsTheSession(t *testing.T) {
	t.Parallel()

	ctx, database := t.Context(), testdb.Pool(t)
	sessions := postgres.NewSessions(database, operator.DefaultID)
	opened := saveSession(t, sessions, emptySession(connectionOne))

	// This stops the save after the check of the revision.
	blocker, err := database.BeginTx(ctx, nil)
	check(t, err)

	_, err = blocker.ExecContext(ctx, `LOCK TABLE station_state`)
	check(t, err)

	saved, changed := make(chan error, oneRow), make(chan error, oneRow)

	go func() {
		saved <- postgres.NewStore16(database, operator.DefaultID).
			SaveChargePoint(
				session.NewContext(ctx, opened), chargepoint.New(identity),
			)
	}()

	const save, both = 1, 2

	waitForLocks(t, database, save)

	go func() {
		_, err := sessions.Save(ctx, opened)
		changed <- err
	}()

	waitForLocks(t, database, both)
	check(t, blocker.Commit())
	check(t, <-saved)
	check(t, <-changed)
}

// waitForLocks returns when as many connections wait for a lock.
func waitForLocks(t *testing.T, database *sql.DB, want int) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	var waiting int
	for ; waiting < want; time.Sleep(time.Millisecond) {
		check(t, database.QueryRowContext(ctx, `SELECT count(*)
			FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'`,
		).Scan(&waiting))
	}
}

// Nothing of a station that was removed comes back under its identity
// (docs/adr/0033).
func TestStore16_LateSaveAfterDelete(t *testing.T) {
	t.Parallel()

	ctx, database := t.Context(), testdb.Pool(t)
	stations := postgres.NewStations(database, operator.DefaultID)
	kept := postgres.NewStore16(database, operator.DefaultID)
	sessions := postgres.NewSessions(database, operator.DefaultID)

	check(t, stations.Create(ctx, registry.New(identity)))

	slow := session.NewContext(
		ctx, saveSession(t, sessions, emptySession(connectionOne)),
	)
	started, event := transaction.Start(identity,
		message[starttransaction.Req](t, startReq),
		message[starttransaction.Conf](t, startConf),
	)

	check(t, stations.Delete(ctx, identity))
	wantError(t, kept.SaveTransaction(slow, started, record(t, event)),
		ocppcore.ErrConflict)

	for _, table := range []string{transactionTable, eventTable} {
		wantNoSecrets(t, database, table)
	}
}

// The first message of a connection can come before its session is stored. Its
// save then counts, until another core stores one.
func TestStore16_SaveBeforeTheSession(t *testing.T) {
	t.Parallel()

	database := testdb.Pool(t)
	kept := postgres.NewStore16(database, operator.DefaultID)
	sessions := postgres.NewSessions(database, operator.DefaultID)
	opened := emptySession(connectionOne)
	ctx := session.NewContext(t.Context(), opened)
	station := chargepoint.New(identity)

	check(t, kept.SaveChargePoint(ctx, station))
	saveSession(t, sessions, opened)
	wantError(t, kept.SaveChargePoint(ctx, station), ocppcore.ErrConflict)
}
