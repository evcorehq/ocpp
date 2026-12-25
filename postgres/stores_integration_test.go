//go:build !unit && !functional

package postgres_test

import (
	"database/sql"
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/evcorehq/ocpp/link"
	"github.com/evcorehq/ocpp/postgres"
	"github.com/evcorehq/ocpp/registry"
	"github.com/evcorehq/ocppcore"
	"github.com/evcorehq/ocppsecurity"
	"github.com/evcorehq/testkit/testdb"
)

const (
	identity      = "CS001"
	identityLower = "cs001"
	otherStation  = "CS002"
	gatewayOne    = "gateway-1"
	gatewayTwo    = "gateway-2"
	connectionOne = "0190a5c8-0000-7000-8000-000000000001"
	connectionTwo = "0190a5c8-0000-7000-8000-000000000002"
	subprotocol   = "ocpp1.6"
	messageId     = "19223201"
	callTimeout   = 45 * time.Second

	// controlId is a message ID that holds U+0000: OCPP-J 1.6 section 4.1.4
	// allows it, and PostgreSQL text does not.
	controlId = "a\x00b"

	// unknownSender is a direction that ocppcore does not name.
	unknownSender ocppcore.Direction = 0

	// unknownProfile is a security profile the spec does not have.
	unknownProfile  = 4
	negativeProfile = -1
)

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func wantError(t *testing.T, got, want error) {
	t.Helper()

	if !errors.Is(got, want) {
		t.Fatalf("error = %v, want %v", got, want)
	}
}

// keyHash returns the hash of a new password.
func keyHash(t *testing.T) ocppsecurity.KeyHash {
	t.Helper()

	hash, err := ocppsecurity.NewAuthorizationKey().Hash()
	check(t, err)

	return hash
}

func wantStation(
	t *testing.T,
	store *postgres.Stations,
	want registry.Station,
) {
	t.Helper()

	got, err := store.Station(t.Context(), identityLower)
	check(t, err)

	if !got.Equal(want) {
		t.Errorf("Station = %+v, want %+v", got, want)
	}
}

func TestStations(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store := postgres.NewStations(testdb.Pool(t))

	_, err := store.Station(ctx, identity)
	wantError(t, err, registry.ErrUnknownStation)

	want := registry.New(identity)
	check(t, store.Create(ctx, want))
	wantStation(t, store, want)
	wantError(t, store.Create(ctx, registry.New(identityLower)),
		registry.ErrStationExists)

	// Every field survives, with the open changes.
	want = want.SetKey(keyHash(t)).
		SetProfile(ocppsecurity.ProfileBasic).
		ProposeKey("change-1", keyHash(t)).
		ProposeProfile("change-2", ocppsecurity.ProfileTLSBasic)
	want.Subprotocol = subprotocol

	check(t, store.Update(ctx, identityLower,
		func(registry.Station) registry.Station { return want }))
	wantStation(t, store, want)

	check(t, store.Delete(ctx, identityLower))
	wantError(t, store.Delete(ctx, identity), registry.ErrUnknownStation)
	wantError(t, store.Update(ctx, identity,
		func(station registry.Station) registry.Station { return station },
	), registry.ErrUnknownStation)
}

func TestStations_List(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store := postgres.NewStations(testdb.Pool(t))

	for _, name := range []string{"b", "C", "a"} {
		check(t, store.Create(ctx, registry.New(name)))
	}

	var names []string

	for _, after := range []string{"", "B"} {
		page, err := store.Stations(ctx, after, len("ab"))
		check(t, err)

		for _, station := range page {
			names = append(names, station.Identity)
		}
	}

	if want := []string{"a", "b", "C"}; !slices.Equal(names, want) {
		t.Errorf("stations = %q, want %q", names, want)
	}
}

func TestStations_RefusesUnknownProfile(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store := postgres.NewStations(testdb.Pool(t))

	for _, profile := range []ocppsecurity.Profile{
		negativeProfile, unknownProfile,
	} {
		err := store.Create(ctx, registry.New(identity).SetProfile(profile))
		if err == nil {
			t.Errorf("Create with security profile %d: no error", profile)
		}
	}
}

// A row that was changed by hand gives an error, not a station that nobody
// can connect as.
func TestStations_RefusesBrokenRows(t *testing.T) {
	t.Parallel()

	for _, change := range []string{
		`authorization_key_hash = 'x'`,
		`key_changes = '{}'`,
		`key_changes = '[{"messageId": "1", "keyHash": "x"}]'`,
		`profile_changes = '{}'`,
	} {
		database := testdb.Pool(t)
		store := postgres.NewStations(database)
		check(t, store.Create(t.Context(), registry.New(identity)))

		_, err := database.ExecContext(
			//nolint:gosec // the statement is fixed above
			t.Context(), "UPDATE station SET "+change,
		)
		check(t, err)

		_, err = store.Station(t.Context(), identity)
		if err == nil {
			t.Errorf("Station with %s: no error", change)
		}
	}
}

// Delete leaves no row of the station in any table, and touches no other
// station.
func TestStations_DeleteRemovesEverything(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	database := testdb.Pool(t)
	store := postgres.NewStations(database)

	for _, name := range []string{identity, otherStation} {
		check(t, store.Create(ctx, registry.New(name)))
		fill(t, database, name)
	}

	check(t, store.Delete(ctx, identity))

	for _, table := range stationTables() {
		var left string

		check(t, database.QueryRowContext(ctx,
			"SELECT string_agg(identity_key, ',') FROM "+table,
		).Scan(&left))

		if left != strings.ToLower(otherStation) {
			t.Errorf("%s holds rows of %q, want only %s",
				table, left, otherStation)
		}
	}
}

// stationTables lists the tables that hold rows of a station.
func stationTables() []string {
	return []string{
		"station", "station_connection", "station_session",
		"station_message_id", "station_state", "connector_status",
		"connector_meter_value", "transaction", "transaction_meter_value",
		"event",
	}
}

// fill adds a row of the station to every table but station.
func fill(t *testing.T, database *sql.DB, name string) {
	t.Helper()

	for _, statement := range []string{
		`INSERT INTO station_connection
			VALUES (lower($1), $1, 'c', 'g', '', true)`,
		`INSERT INTO station_session
			VALUES (lower($1), $1, 'c', '', now(), 0, 'null', '[]', '[]')`,
		`INSERT INTO station_message_id VALUES (lower($1), 'c', 1, 'm')`,
		`INSERT INTO station_state VALUES (lower($1), $1, '', '', 'null')`,
		`INSERT INTO connector_status VALUES (lower($1), '', 1, '{}', now())`,
		`INSERT INTO connector_meter_value VALUES (lower($1), '', 1, '{}')`,
		`INSERT INTO transaction
			VALUES (lower($1), $1, '', '1', '{}', '{}', 'null')`,
		`INSERT INTO transaction_meter_value
			VALUES (lower($1), '', '1', 0, '{}')`,
		`INSERT INTO event (subprotocol, payload, identity_key)
			VALUES ('', '', lower($1))`,
	} {
		_, err := database.ExecContext(t.Context(), statement, name)
		if err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
}

func conn(stationID, connectionID, gatewayID string) link.Conn {
	return link.Conn{
		StationID:    stationID,
		ConnectionID: connectionID,
		GatewayID:    gatewayID,
		Subprotocol:  subprotocol,
	}
}

func wantLink(
	t *testing.T,
	store *postgres.Connections,
	want link.Link,
) {
	t.Helper()

	got, err := store.Link(t.Context(), identity)
	check(t, err)

	if got != want {
		t.Errorf("Link = %+v, want %+v", got, want)
	}
}

// Closing a connection that a newer one replaced changes nothing. Closing
// the open one keeps its record, closed.
func TestConnections(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store := postgres.NewConnections(testdb.Pool(t))

	_, err := store.Link(ctx, identity)
	wantError(t, err, link.ErrOffline)

	older := conn(identity, connectionOne, gatewayOne)
	newer := conn(identityLower, connectionTwo, gatewayTwo)

	check(t, store.Open(ctx, older))
	check(t, store.Open(ctx, newer))

	steps := []struct {
		conn   link.Conn
		closed bool
		open   bool
	}{
		{older, false, true},
		{conn(identity, connectionTwo, gatewayOne), false, true},
		{newer, true, false},
		{newer, false, false},
	}

	for _, step := range steps {
		closed, err := store.Close(ctx, step.conn)
		check(t, err)

		if closed != step.closed {
			t.Errorf("Close(%+v) = %t, want %t",
				step.conn, closed, step.closed)
		}

		wantLink(t, store, link.Link{Conn: newer, Open: step.open})
	}
}

// Node lists the open connections of one gateway node only.
func TestConnections_Node(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store := postgres.NewConnections(testdb.Pool(t))

	want := []link.Conn{
		conn(identity, connectionOne, gatewayOne),
		conn(otherStation, connectionTwo, gatewayOne),
	}
	closed := conn("CS003", connectionOne, gatewayOne)

	for _, open := range append(slices.Clone(want),
		closed, conn("CS004", connectionOne, gatewayTwo)) {
		check(t, store.Open(ctx, open))
	}

	_, err := store.Close(ctx, closed)
	check(t, err)

	got, err := store.Node(ctx, gatewayOne)
	check(t, err)

	if !slices.Equal(got, want) {
		t.Errorf("Node = %+v, want %+v", got, want)
	}

	connected, err := store.Connected(
		ctx, []string{identityLower, "CS003", "CS404"},
	)
	check(t, err)

	if !maps.Equal(connected, map[string]bool{identityLower: true}) {
		t.Errorf("Connected = %v, want only %s", connected, identityLower)
	}
}

// sessionAt returns a session with something in every field.
func sessionAt(now time.Time) ocppcore.Session {
	pending := func(messageID, action string) ocppcore.PendingCall {
		return ocppcore.PendingCall{
			MessageId: messageID,
			Action:    action,
			SentAt:    now,
			Deadline:  now.Add(callTimeout),
		}
	}

	return ocppcore.Session{
		Identity:     identity,
		ConnectionId: connectionOne,
		Subprotocol:  subprotocol,
		ConnectedAt:  now,
		Timeout:      callTimeout,
		ToStation:    pending("csms-1", "Reset"),
		FromStation: []ocppcore.PendingCall{
			pending(controlId, "Heartbeat"), pending("é", "Authorize"),
		},
		Outbox: []ocppcore.Outgoing{
			{
				Call: false, MessageId: messageId, Action: "",
				Frame: `[3,"19223201",{"note":"<é>\u0000"}]`,
			},
			{
				Call: true, MessageId: "csms-2", Action: "ClearCache",
				Frame: `[2,"csms-2","ClearCache",{}]`,
			},
		},
	}
}

// noCall is the zero PendingCall: no CALL in flight.
var noCall ocppcore.PendingCall //nolint:gochecknoglobals // a zero value

func emptySession(connectionID string) ocppcore.Session {
	return ocppcore.Session{
		Identity:     identityLower,
		ConnectionId: connectionID,
		Subprotocol:  subprotocol,
		ConnectedAt:  time.Now().UTC().Truncate(time.Microsecond),
		Timeout:      ocppcore.ResponseTimeout,
		ToStation:    noCall,
		FromStation:  nil,
		Outbox:       nil,
	}
}

func wantSession(
	t *testing.T,
	store *postgres.Sessions,
	want ocppcore.Session,
) {
	t.Helper()

	got, err := store.Load(t.Context(), identity)
	check(t, err)

	if !got.ConnectedAt.Equal(want.ConnectedAt) {
		t.Errorf("ConnectedAt = %v, want %v",
			got.ConnectedAt, want.ConnectedAt)
	}

	got.ConnectedAt = want.ConnectedAt
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Load = %+v, want %+v", got, want)
	}
}

func TestSessions_SaveLoad(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store := postgres.NewSessions(testdb.Pool(t))

	_, err := store.Load(ctx, identity)
	wantError(t, err, ocppcore.ErrNoSession)

	full := sessionAt(time.Now().UTC().Truncate(time.Microsecond))
	check(t, store.Save(ctx, full))
	wantSession(t, store, full)

	// A newer connection replaces the session, whatever the case of the
	// identity.
	newer := emptySession(connectionTwo)
	check(t, store.Save(ctx, newer))
	wantSession(t, store, newer)
}

func messageKey(connectionID, id string) ocppcore.MessageKey {
	return ocppcore.MessageKey{
		Identity:     identity,
		ConnectionId: connectionID,
		Sender:       ocppcore.StationToCSMS,
		MessageId:    id,
	}
}

// wantSeen checks that the store recorded exactly the keys in taken, out
// of taken and fresh.
func wantSeen(
	t *testing.T,
	store *postgres.Sessions,
	taken, fresh []ocppcore.MessageKey,
) {
	t.Helper()

	for index, key := range slices.Concat(taken, fresh) {
		got, err := store.Seen(t.Context(), key)
		check(t, err)

		if want := index < len(taken); got != want {
			t.Errorf("Seen(%+v) = %t, want %t", key, got, want)
		}
	}
}

// Save stores the session and the message IDs together or not at all.
func TestSessions_SaveDuplicateStoresNothing(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store := postgres.NewSessions(testdb.Pool(t))
	first := emptySession(connectionOne)
	taken := messageKey(connectionOne, controlId)
	fresh := messageKey(connectionOne, messageId)

	check(t, store.Save(ctx, first, taken))

	err := store.Save(ctx, emptySession(connectionTwo), fresh, taken)
	wantError(t, err, ocppcore.ErrDuplicateMessageId)

	wantSession(t, store, first)

	// The rule holds per sender and per connection.
	otherSender := taken
	otherSender.Sender = ocppcore.CSMSToStation

	lower := taken
	lower.Identity = identityLower

	wantSeen(t, store,
		[]ocppcore.MessageKey{taken, lower},
		[]ocppcore.MessageKey{
			fresh, otherSender, messageKey(connectionTwo, controlId),
		},
	)
}

// Deleting a replaced connection forgets its message IDs and keeps the
// session of the newer one.
func TestSessions_Delete(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store := postgres.NewSessions(testdb.Pool(t))
	older := messageKey(connectionOne, messageId)
	newer := messageKey(connectionTwo, messageId)

	check(t, store.Save(ctx, emptySession(connectionOne), older))

	current := emptySession(connectionTwo)
	check(t, store.Save(ctx, current, newer))

	wantError(t,
		store.Delete(ctx, identity, connectionOne), ocppcore.ErrNoSession)
	wantSeen(t, store,
		[]ocppcore.MessageKey{newer}, []ocppcore.MessageKey{older})
	wantSession(t, store, current)

	check(t, store.Delete(ctx, identity, connectionTwo))
	wantSeen(t, store, nil, []ocppcore.MessageKey{newer})

	_, err := store.Load(ctx, identity)
	wantError(t, err, ocppcore.ErrNoSession)
}

// Every method reports the fault of the database.
func TestStations_ClosedDatabase(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store := postgres.NewStations(closedDatabase(t))

	_, err := store.Station(ctx, identity)
	wantFault(t, err)

	_, err = store.Stations(ctx, "", len(identity))
	wantFault(t, err)
	wantFault(t, store.Create(ctx, registry.New(identity)))
	wantFault(t, store.Update(ctx, identity,
		func(station registry.Station) registry.Station { return station }))
	wantFault(t, store.Delete(ctx, identity))
}

func TestConnections_ClosedDatabase(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store := postgres.NewConnections(closedDatabase(t))
	open := conn(identity, connectionOne, gatewayOne)

	_, err := store.Link(ctx, identity)
	wantFault(t, err)

	_, err = store.Node(ctx, gatewayOne)
	wantFault(t, err)

	_, err = store.Connected(ctx, []string{identity})
	wantFault(t, err)

	_, err = store.Close(ctx, open)
	wantFault(t, err)
	wantFault(t, store.Open(ctx, open))
}

func TestSessions_ClosedDatabase(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store := postgres.NewSessions(closedDatabase(t))

	_, err := store.Load(ctx, identity)
	wantFault(t, err)

	_, err = store.Seen(ctx, messageKey(connectionOne, messageId))
	wantFault(t, err)
	wantFault(t, store.Save(ctx, emptySession(connectionOne)))
	wantFault(t, store.Delete(ctx, identity, connectionOne))
}

func closedDatabase(t *testing.T) *sql.DB {
	t.Helper()

	database := testdb.Pool(t)
	_ = database.Close()

	return database
}

func wantFault(t *testing.T, err error) {
	t.Helper()

	if err == nil {
		t.Error("no error on a closed database")
	}
}

// A message key with a direction that ocppcore does not name is refused.
func TestSessions_SaveUnknownSender(t *testing.T) {
	t.Parallel()

	store := postgres.NewSessions(testdb.Pool(t))
	key := messageKey(connectionOne, messageId)
	key.Sender = unknownSender

	if store.Save(t.Context(), emptySession(connectionOne), key) == nil {
		t.Error("Save: no error for an unknown sender")
	}
}
