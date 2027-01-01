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
	domain "github.com/evcorehq/ocpp16/events"
	"github.com/evcorehq/ocpp16/transaction"
	"github.com/evcorehq/ocpp16messages/starttransaction"
	"github.com/evcorehq/testkit/testdb"
)

// The tests of this file hold up one statement with a lock, and count the
// connections that wait for one.
const (
	oneWaits  = 1
	bothWait  = 2
	shortWait = 3 * time.Second
)

// block runs a statement that takes a lock, and returns what gives it back.
func block(
	t *testing.T, database *sql.DB, statement string, args ...any,
) func() {
	t.Helper()

	blocker, err := database.BeginTx(t.Context(), nil)
	check(t, err)

	_, err = blocker.ExecContext(t.Context(), statement, args...)
	check(t, err)

	return func() { check(t, blocker.Commit()) }
}

// async runs work, and gives its error on a channel.
func async(work func() error) <-chan error {
	done := make(chan error, oneRow)

	go func() { done <- work() }()

	return done
}

// disconnected returns the event of a connection that closed without a close
// frame (RFC 6455 section 7.4.1).
func disconnected(t *testing.T) domain.Record {
	t.Helper()

	const abnormal = 1006

	return record(t, chargepoint.Disconnected{
		Identity: identity, Code: abnormal, Reason: "",
	})
}

// Delete waits for a save in progress, and then takes what it saved too
// (docs/adr/0033).
func TestStations_DeleteDuringSave(t *testing.T) {
	t.Parallel()

	// eventLock is the lock of the log of events.
	const eventLock = int64(0x6f63707065766e74)

	ctx, database := t.Context(), testdb.Pool(t)
	stations := postgres.NewStations(database, operator.DefaultID)
	kept := postgres.NewStore16(database, operator.DefaultID)
	sessions := postgres.NewSessions(database, operator.DefaultID)

	registerStation(t, database, identity)

	current := session.NewContext(
		ctx, saveSession(t, sessions, emptySession(connectionOne)),
	)
	started, event := transaction.Start(identity,
		message[starttransaction.Req](t, startReq),
		message[starttransaction.Conf](t, startConf),
	)

	release := block(t, database, `SELECT pg_advisory_xact_lock($1)`, eventLock)
	saved := async(func() error {
		return kept.SaveTransaction(current, started, record(t, event))
	})

	waitForLocks(t, database, oneWaits)

	deleted := async(func() error { return stations.Delete(ctx, identity) })

	waitForLocks(t, database, bothWait)
	release()
	check(t, <-saved)
	check(t, <-deleted)

	for _, table := range []string{transactionTable, eventTable} {
		wantNoSecrets(t, database, table)
	}
}

// Another core can end a connection again after its station was removed. The
// event stays there once, without the identity.
func TestStore16_ConnectionEventAfterDelete(t *testing.T) {
	t.Parallel()

	ctx, database := t.Context(), testdb.Pool(t)
	stations := postgres.NewStations(database, operator.DefaultID)
	kept := postgres.NewStore16(database, operator.DefaultID)
	closed := disconnected(t)

	registerStation(t, database, identity)
	check(t, kept.SaveConnectionEvent(ctx, connectionOne, closed))
	check(t, stations.Delete(ctx, identity))
	check(t, kept.SaveConnectionEvent(ctx, connectionOne, closed))

	wantNoSecrets(t, database, eventTable)

	if got := len(rowsOf(t, database, eventTable)); got != oneRow {
		t.Errorf("the connection closed %d times", got)
	}
}

// A station that is being removed never holds up the events of another one.
func TestStations_DeleteHoldsUpNoOtherStation(t *testing.T) {
	t.Parallel()

	ctx, database := t.Context(), testdb.Pool(t)
	stations := postgres.NewStations(database, operator.DefaultID)
	kept := postgres.NewStore16(database, operator.DefaultID)
	closed := disconnected(t)
	opened := record(t, chargepoint.Connected{
		Identity: otherStation, Subprotocol: subprotocol,
	})

	registerStation(t, database, identity)
	registerStation(t, database, otherStation)

	started, event := transaction.Start(identity,
		message[starttransaction.Req](t, startReq),
		message[starttransaction.Conf](t, startConf),
	)
	check(t, kept.SaveTransaction(ctx, started, record(t, event)))
	check(t, kept.SaveConnectionEvent(ctx, connectionOne, closed))

	// A long history keeps Delete at work in the same way.
	release := block(t, database, `LOCK TABLE transaction_event`)
	deleted := async(func() error { return stations.Delete(ctx, identity) })

	waitForLocks(t, database, oneWaits)

	// Another core ends the connection of the station again.
	ended := async(func() error {
		return kept.SaveConnectionEvent(ctx, connectionOne, closed)
	})

	waitForLocks(t, database, bothWait)

	short, stop := context.WithTimeout(ctx, shortWait)
	defer stop()

	err := kept.SaveConnectionEvent(short, connectionTwo, opened)
	if err != nil {
		t.Errorf("the other station waits for the removal: %v", err)
	}

	release()
	check(t, <-deleted)
	check(t, <-ended)
}

// Delete removes the message IDs of the connection, also the one of a save in
// progress on another core.
func TestSessions_DeleteDuringSave(t *testing.T) {
	t.Parallel()

	ctx, database := t.Context(), testdb.Pool(t)
	sessions := postgres.NewSessions(database, operator.DefaultID)
	opened := saveSession(t, sessions, emptySession(connectionOne))

	release := block(t, database, `SELECT 1 FROM station_session FOR UPDATE`)
	saved := async(func() error {
		_, err := sessions.Save(ctx, opened, messageKey(connectionOne, "m1"))

		return err //nolint:wrapcheck // The test checks it.
	})

	waitForLocks(t, database, oneWaits)

	deleted := async(func() error {
		return sessions.Delete(ctx, identity, connectionOne)
	})

	waitForLocks(t, database, bothWait)
	release()
	check(t, <-saved)
	check(t, <-deleted)

	for _, table := range []string{sessionTable, messageTable} {
		if got := rowsOf(t, database, table); len(got) != noRows {
			t.Errorf("%s has rows of a closed connection: %q", table, got)
		}
	}
}
