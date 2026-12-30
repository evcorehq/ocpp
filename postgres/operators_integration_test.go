//go:build !unit && !functional

package postgres_test

import (
	"database/sql"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/evcorehq/ocpp/internal/testutil"
	"github.com/evcorehq/ocpp/link"
	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/ocpp/postgres"
	"github.com/evcorehq/ocpp16/chargepoint"
	store16 "github.com/evcorehq/ocpp16/store"
	"github.com/evcorehq/ocpp16/transaction"
	"github.com/evcorehq/ocpp16messages/metervalues"
	"github.com/evcorehq/ocpp16messages/starttransaction"
	engine201 "github.com/evcorehq/ocpp201/store"
	engine21 "github.com/evcorehq/ocpp21/store"
	"github.com/evcorehq/ocppcore"
	"github.com/evcorehq/ocppcore/registry"
	"github.com/evcorehq/testkit/testdb"
)

const (
	acme     = "acme"
	otherCPO = "energia-sur"
)

func TestOperators(t *testing.T) {
	t.Parallel()

	testutil.OperatorStore(t, postgres.NewOperators(testdb.Pool(t)))
}

func TestOperators_ClosedDatabase(t *testing.T) {
	t.Parallel()

	store := postgres.NewOperators(closedDatabase(t))
	testutil.OperatorStoreFault(t.Context(), t, store)

	_, err := store.OnNode(t.Context(), gatewayOne)
	wantFault(t, err)
}

// addOperator adds an operator and returns its id.
func addOperator(t *testing.T, database *sql.DB, slug operator.Slug) string {
	t.Helper()

	added := operator.Operator{
		ID: operator.NewID(), Name: string(slug), Slug: slug,
		DeciderAddress: "",
	}
	check(t, postgres.NewOperators(database).Create(
		t.Context(), added, operator.HashToken(operator.NewToken()),
	))

	return added.ID
}

// A station needs its operator, and an operator with a station stays. Its
// history goes with it.
func TestOperators_Delete(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	database := testdb.Pool(t)
	operators := postgres.NewOperators(database)
	gone, kept := addOperator(t, database, acme),
		addOperator(t, database, otherCPO)

	for _, id := range []string{gone, kept} {
		check(t, postgres.NewStations(database, id).Create(
			ctx, registry.New(identity),
		))
		check(t, postgres.NewStore16(database, id).SaveConnectionEvent(
			ctx, connectionOne, connected(t),
		))
	}

	wantError(t, operators.Delete(ctx, gone), operator.ErrHasStations)

	check(t, postgres.NewStations(database, gone).Delete(ctx, identity))
	eventsAfter(t, postgres.NewEventLog(database, gone),
		"", allEvents, oneEvent)
	check(t, operators.Delete(ctx, gone))

	eventsAfter(t, postgres.NewEventLog(database, gone),
		"", allEvents, noEvents)
	eventsAfter(t, postgres.NewEventLog(database, kept),
		"", allEvents, oneEvent)

	_, err := postgres.NewStations(database, kept).Station(ctx, identity)
	check(t, err)

	err = postgres.NewStations(database, gone).Create(
		ctx, registry.New(identity),
	)
	if err == nil {
		t.Error("a station without an operator: no error")
	}
}

// Delete takes every row of the operator, and none of another one.
func TestOperators_DeleteEveryRow(t *testing.T) {
	t.Parallel()

	ctx, database := t.Context(), testdb.Pool(t)
	gone, kept := addOperator(t, database, acme),
		addOperator(t, database, otherCPO)

	fillOperator(t, database, gone)
	fillOperator(t, database, kept)

	before := stateOf(t, database, kept)
	events := len(rowsOf(t, database, "transaction_event"))

	// The rows of the live station stay, so that each table has some.
	_, err := database.ExecContext(ctx,
		"UPDATE station SET deleted_at = now() WHERE operator_id = $1", gone)
	check(t, err)
	check(t, postgres.NewOperators(database).Delete(ctx, gone))

	if after := stateOf(t, database, kept); after != before {
		t.Errorf("state of the other operator:\n%s\nwas:\n%s", after, before)
	}

	for _, table := range operatorTables(t, database) {
		wantNoRowOf(t, database, table, gone)
	}

	const operators = 2

	left := len(rowsOf(t, database, "transaction_event"))
	if left*operators != events {
		t.Errorf("%d of %d transaction events left", left, events)
	}
}

// wantNoRowOf checks that no row of table names the operator.
func wantNoRowOf(t *testing.T, database *sql.DB, table, owner string) {
	t.Helper()

	for _, row := range rowsOf(t, database, table) {
		if strings.Contains(row, owner) {
			t.Errorf("%s still has %s", table, row)
		}
	}
}

// Delete waits for a station that is being added, and then refuses.
func TestOperators_DeleteWaitsForAStation(t *testing.T) {
	t.Parallel()

	ctx, database := t.Context(), testdb.Pool(t)
	owner := addOperator(t, database, acme)

	adding, err := database.BeginTx(ctx, nil)
	check(t, err)

	_, err = adding.ExecContext(ctx, `INSERT INTO station
		(operator_id, identity_key, identity, security_profile)
		VALUES ($1, 'cs1', 'cs1', 0)`, owner)
	check(t, err)

	deleted := make(chan error, oneRow)

	go func() {
		deleted <- postgres.NewOperators(database).Delete(ctx, owner)
	}()

	for waiting := false; !waiting; time.Sleep(time.Millisecond) {
		check(t, database.QueryRowContext(ctx, `SELECT EXISTS (
			SELECT FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'
		)`).Scan(&waiting))
	}

	check(t, adding.Commit())
	wantError(t, <-deleted, operator.ErrHasStations)
}

// OnNode gives each operator once, and only the ones with an open connection
// on the node.
func TestOperators_OnNode(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	database := testdb.Pool(t)
	first := postgres.NewConnections(
		database, addOperator(t, database, acme),
	)
	second := postgres.NewConnections(
		database, addOperator(t, database, otherCPO),
	)

	check(t, first.Open(ctx, conn(identity, connectionOne, gatewayOne)))
	check(t, first.Open(ctx, conn(otherStation, connectionTwo, gatewayOne)))
	check(t, second.Open(ctx, conn(identity, connectionOne, gatewayTwo)))

	for node, want := range map[string][]string{
		gatewayOne: {acme}, gatewayTwo: {otherCPO}, "gateway-3": nil,
	} {
		got, err := postgres.NewOperators(database).OnNode(ctx, node)
		check(t, err)

		if !slices.Equal(got, want) {
			t.Errorf("OnNode(%s) = %q, want %q", node, got, want)
		}
	}
}

// Two operators can have a station with the same identity, connection and
// messages. Neither sees or changes the state of the other one
// (docs/adr/0040).
func TestStores_KeepOperatorsApart(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	database := testdb.Pool(t)
	first, second := addOperator(t, database, acme),
		addOperator(t, database, otherCPO)

	fillOperator(t, database, first)
	wantNoState(t, database, second)

	fillOperator(t, database, second)
	before := stateOf(t, database, second)

	// Everything that changes or removes the station of the first operator
	// leaves the one of the second alone.
	stations := postgres.NewStations(database, first)
	check(t, stations.Update(ctx, identity,
		func(station registry.Station) registry.Station {
			return station.SetKey(keyHash(t))
		}))
	check(t, postgres.NewSessions(database, first).Delete(
		ctx, identity, connectionOne,
	))

	_, err := postgres.NewConnections(database, first).Close(
		ctx, conn(identity, connectionOne, gatewayOne),
	)
	check(t, err)
	check(t, stations.Delete(ctx, identity))

	if after := stateOf(t, database, second); after != before {
		t.Errorf("state of the second operator:\n%s\nwas:\n%s",
			after, before)
	}
}

// fillOperator writes a station of the operator to every table.
func fillOperator(t *testing.T, database *sql.DB, operatorID string) {
	t.Helper()

	ctx := t.Context()

	check(t, postgres.NewStations(database, operatorID).Create(
		ctx, registry.New(identity),
	))
	check(t, postgres.NewConnections(database, operatorID).Open(
		ctx, conn(identity, connectionOne, gatewayOne),
	))
	saveSession(t, postgres.NewSessions(database, operatorID),
		sessionAt(time.Now().UTC().Truncate(time.Microsecond)),
		messageKey(connectionOne, messageId),
	)

	charge := postgres.NewStore16(database, operatorID)
	check(t, charge.SaveChargePoint(
		ctx, chargepoint.New(identity), connected(t),
	))

	started, event := transaction.Start(
		identity,
		message[starttransaction.Req](t, startReq),
		message[starttransaction.Conf](t, startConf),
	)
	started, _, err := started.RecordMeterValues(
		message[metervalues.Req](t, firstValues),
	)
	check(t, err)
	check(t, charge.SaveTransaction(ctx, started, record(t, event)))
	check(t, charge.SaveConnectionEvent(ctx, connectionOne, connected(t)))

	fill201(t, postgres.NewStore201(database, operatorID))
	fill21(t, postgres.NewStore21(database, operatorID))
}

// wantNoState checks that no store of the operator has the station.
func wantNoState(
	t *testing.T, database *sql.DB, operatorID string,
) {
	t.Helper()

	ctx := t.Context()

	_, err := postgres.NewStations(database, operatorID).Station(ctx, identity)
	wantError(t, err, registry.ErrUnknownStation)

	routes := postgres.NewConnections(database, operatorID)

	_, err = routes.Link(ctx, identity)
	wantError(t, err, link.ErrOffline)

	open, err := routes.Node(ctx, gatewayOne)
	check(t, err)

	online, err := routes.Connected(ctx, []string{identity})
	check(t, err)

	if len(open) != noRows || online[identity] || online[identityLower] {
		t.Errorf("connections = %v, %v", open, online)
	}

	sessions := postgres.NewSessions(database, operatorID)

	_, err = sessions.Load(ctx, identity)
	wantError(t, err, ocppcore.ErrNoSession)
	wantSeen(t, sessions, nil, []ocppcore.MessageKey{
		messageKey(connectionOne, messageId),
	})

	charge := postgres.NewStore16(database, operatorID)

	_, err = charge.ChargePoint(ctx, identity)
	wantError(t, err, store16.ErrNotFound)

	transactions, err := charge.Transactions(ctx, identity, nil, allEvents)
	if err != nil || len(transactions) != noRows {
		t.Errorf("transactions = %v, %v", transactions, err)
	}

	_, err = postgres.NewStore201(database, operatorID).ChargingStation(
		ctx, identity201(t, identity),
	)
	wantError(t, err, engine201.ErrNotFound)

	_, err = postgres.NewStore201(database, operatorID).Transaction(
		ctx, identity201(t, identity), transactionId201(t, transaction201),
	)
	wantError(t, err, engine201.ErrNotFound)

	_, err = postgres.NewStore21(database, operatorID).ChargingStation(
		ctx, identity21(t, identity),
	)
	wantError(t, err, engine21.ErrNotFound)

	eventsAfter(t, postgres.NewEventLog(database, operatorID),
		"", allEvents, noEvents)
}

// stateOf returns the rows of the operator in every table, as text.
func stateOf(
	t *testing.T, database *sql.DB, operatorID string,
) string {
	t.Helper()

	var all strings.Builder

	for _, table := range operatorTables(t, database) {
		var rows string

		check(t, database.QueryRowContext(t.Context(), "SELECT coalesce("+
			"string_agg(each::text, E'\n' ORDER BY each::text), '') "+
			"FROM "+table+" AS each WHERE operator_id = $1", operatorID,
		).Scan(&rows))

		if rows == "" {
			t.Errorf("table %s has no row of the operator", table)
		}

		all.WriteString(table + ":\n" + rows + "\n")
	}

	return all.String()
}

// operatorTables returns every table of a station: each one names the
// operator.
func operatorTables(t *testing.T, database *sql.DB) []string {
	t.Helper()

	var names string

	check(t, database.QueryRowContext(t.Context(), `
		SELECT string_agg(table_name, ' ' ORDER BY table_name)
		FROM information_schema.columns
		WHERE table_schema = 'public' AND column_name = 'operator_id'`,
	).Scan(&names))

	return strings.Fields(names)
}
