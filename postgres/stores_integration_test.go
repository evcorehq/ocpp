//go:build !unit && !functional

package postgres_test

import (
	"database/sql"
	"errors"
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/evcorehq/ocpp/link"
	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/ocpp/postgres"
	"github.com/evcorehq/ocppcore"
	"github.com/evcorehq/ocppcore/registry"
	"github.com/evcorehq/ocppsecurity"
	"github.com/evcorehq/testkit/testdb"
)

// The instructions of the CSMS for a pending station.
const (
	askedID, otherID                = "m-1", "m-2"
	firstEvse, secondEvse, reportID = int32(1), int32(2), int32(7)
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
	slotOne       = "1"
	callTimeout   = 45 * time.Second

	// controlId is a message ID that holds U+0000: OCPP-J 1.6 section 4.1.4
	// allows it, and PostgreSQL text does not.
	controlId = "a\x00b"

	// unknownSender is a direction that ocppcore does not name.
	unknownSender ocppcore.Direction = 0

	// notSaved is the Revision of a session that no store has.
	notSaved = 0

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
	store := postgres.NewStations(testdb.Pool(t), operator.DefaultID)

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
		SetCertificateSubject(ocppsecurity.StationSubject{
			SerialNumber: "SN-0001", OrganizationName: "Example CPO",
		}).
		ProposeKey("change-1", "", keyHash(t)).
		ProposeKey("change-1", slotOne, keyHash(t)).
		ProposeProfile("change-2", slotOne, ocppsecurity.ProfileTLSBasic)
	want.Subprotocol = subprotocol
	want.ActiveSlot = slotOne
	want.NetworkKeys = []registry.NetworkKey{
		{Slot: slotOne, Key: keyHash(t)},
	}

	check(t, store.Update(ctx, identityLower,
		func(registry.Station) registry.Station { return want }))
	wantStation(t, store, want)

	check(t, store.Delete(ctx, identityLower))
	wantError(t, store.Delete(ctx, identity), registry.ErrUnknownStation)
	wantError(t, store.Update(ctx, identity,
		func(station registry.Station) registry.Station { return station },
	), registry.ErrUnknownStation)
}

// PostgreSQL text refuses U+0000. A station with such an identity cannot exist,
// so it is unknown and offline, and no fault of the database: the queue gives a
// message back for as long as a fault lasts.
func TestStores_IdentityWithNul(t *testing.T) {
	t.Parallel()

	const refused = "CS\x001"

	ctx, database := t.Context(), testdb.Pool(t)
	stations := postgres.NewStations(database, operator.DefaultID)

	_, err := stations.Station(ctx, refused)
	wantError(t, err, registry.ErrUnknownStation)
	wantError(t, stations.Delete(ctx, refused), registry.ErrUnknownStation)
	wantError(t, stations.Update(ctx, refused,
		func(station registry.Station) registry.Station { return station },
	), registry.ErrUnknownStation)

	_, err = postgres.NewConnections(database, operator.DefaultID).
		Link(ctx, refused)
	wantError(t, err, link.ErrOffline)
}

func TestStations_List(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store := postgres.NewStations(testdb.Pool(t), operator.DefaultID)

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
	store := postgres.NewStations(testdb.Pool(t), operator.DefaultID)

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
		`network_keys = '{}'`,
		`network_keys = '[{"slot": "1", "keyHash": "x"}]'`,
	} {
		database := testdb.Pool(t)
		store := postgres.NewStations(database, operator.DefaultID)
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

func conn(stationID, connectionID, gatewayID string) link.Conn {
	return link.Conn{
		StationID:    stationID,
		ConnectionID: connectionID,
		GatewayID:    gatewayID,
		BootID:       "0190a5c8-0000-7000-8000-000000000000",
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
	store := postgres.NewConnections(testdb.Pool(t), operator.DefaultID)

	_, err := store.Link(ctx, identity)
	wantError(t, err, link.ErrOffline)

	older := conn(identity, connectionOne, gatewayOne)
	newer := conn(identityLower, connectionTwo, gatewayTwo)
	newer.BootID = "0190a5c8-0000-7000-8000-000000000001"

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
	store := postgres.NewConnections(testdb.Pool(t), operator.DefaultID)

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
			Caller:    "core-reply/1#2",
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
				Frame:  `[3,"19223201",{"note":"<é>\u0000"}]`,
				Caller: "", Deadline: time.Time{},
			},
			{
				Call: true, MessageId: "csms-2", Action: "ClearCache",
				Frame:  `[2,"csms-2","ClearCache",{}]`,
				Caller: "core-reply/1#3", Deadline: now.Add(callTimeout),
			},
		},
		Sent: []ocppcore.Outgoing{{
			Call: false, MessageId: "sent", Action: "",
			Frame: `[3,"sent",{}]`, Caller: "", Deadline: time.Time{},
		}},
		Revision: notSaved,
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
		Sent:         nil,
		Revision:     notSaved,
	}
}

// saveSession saves session with the keys in taken, and returns it as the store
// has it.
func saveSession(
	t *testing.T,
	store *postgres.Sessions,
	session ocppcore.Session,
	taken ...ocppcore.MessageKey,
) ocppcore.Session {
	t.Helper()

	saved, err := store.Save(t.Context(), session, taken...)
	check(t, err)

	return saved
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
	store := postgres.NewSessions(testdb.Pool(t), operator.DefaultID)
	first := emptySession(connectionOne)
	taken := messageKey(connectionOne, controlId)
	fresh := messageKey(connectionOne, messageId)

	first = saveSession(t, store, first, taken)

	_, err := store.Save(ctx, emptySession(connectionTwo), fresh, taken)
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
	store := postgres.NewSessions(testdb.Pool(t), operator.DefaultID)
	older := messageKey(connectionOne, messageId)
	newer := messageKey(connectionTwo, messageId)

	first := saveSession(t, store, emptySession(connectionOne), older)
	current := emptySession(connectionTwo)
	current.Revision = first.Revision
	current = saveSession(t, store, current, newer)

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
	store := postgres.NewStations(closedDatabase(t), operator.DefaultID)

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
	store := postgres.NewConnections(closedDatabase(t), operator.DefaultID)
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
	store := postgres.NewSessions(closedDatabase(t), operator.DefaultID)

	_, err := store.Load(ctx, identity)
	wantFault(t, err)

	_, err = store.Seen(ctx, messageKey(connectionOne, messageId))
	wantFault(t, err)

	_, err = store.Save(ctx, emptySession(connectionOne))
	wantFault(t, err)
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

	store := postgres.NewSessions(testdb.Pool(t), operator.DefaultID)
	key := messageKey(connectionOne, messageId)
	key.Sender = unknownSender

	_, err := store.Save(t.Context(), emptySession(connectionOne), key)
	if err == nil {
		t.Error("Save: no error for an unknown sender")
	}
}
