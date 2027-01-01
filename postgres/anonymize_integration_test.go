//go:build !unit && !functional

package postgres_test

import (
	"database/sql"
	"slices"
	"strings"
	"testing"

	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/ocpp/postgres"
	store16 "github.com/evcorehq/ocpp16/store"
	shared "github.com/evcorehq/ocppapi/events"
	pb "github.com/evcorehq/ocppapi/ocpp16/events"
	"github.com/evcorehq/ocppapi/specjson"
	"github.com/evcorehq/ocppcore/registry"
	"github.com/evcorehq/testkit/testdb"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"
)

// The rows of the tests hold these texts: a driver, the fleet of the driver
// and any other text that names somebody.
const (
	driver = "DRIVER-7"
	fleet  = "FLEET-9"
	secret = "secret"
)

// The tables with the history of a station.
const (
	eventTable            = "event"
	sessionTable          = "station_session"
	messageTable          = "station_message_id"
	stateTable            = "station_state"
	statusTable           = "connector_status"
	valueTable            = "connector_meter_value"
	transactionTable      = "transaction"
	transactionEventTable = "transaction_event"
)

const (
	// manyRows is more than two batches of Delete.
	manyRows   = 1203
	meterStart = 7
	meterStop  = 1500
	noRows     = 0
	oneRow     = 1
)

// connectedEvent and startEvent are events in the text form of protobuf.
const (
	connectedEvent = `connected { subprotocol: "ocpp1.6" }`
	startEvent     = `start_transaction { id_tag: "DRIVER-7"
		id_tag_info { parent_id_tag: "FLEET-9" } }`
)

// personalEvents returns events that hold every kind of personal data.
func personalEvents() []string {
	return []string{
		connectedEvent,
		startEvent,
		`disconnected { reason: "secret" }`,
		`boot_notification {
			charge_point_vendor: "Vendor" charge_box_serial_number: "secret"
			charge_point_serial_number: "secret" iccid: "secret"
			imsi: "secret" meter_serial_number: "secret" }`,
		`status_notification {
			info: "secret" vendor_id: "v" vendor_error_code: "secret" }`,
		`stop_transaction { id_tag: "driver-7" meter_stop: 1500
			id_tag_info { parent_id_tag: "FLEET-9" }
			transaction_data { sampled_value { value: "9" } sampled_value {
				value: "secret" format: VALUE_FORMAT_SIGNED_DATA } } }`,
		`data_transfer { vendor_id: "Vendor" message_id: "m"
			data: "secret" response_data: "secret" }`,
		`security_event_notification {
			type: "Tampering" tech_info: "secret" }`,
		`call_refused { action: "StopTransaction" unique_id: "7"
			error_code: "FormationViolation" error_description: "secret: no"
			payload: "{\"idTag\":\"DRIVER-7\"}" }`,
	}
}

// secrets are the texts that no row may hold after Delete, in lower case.
func secrets() []string {
	return []string{
		identityLower, strings.ToLower(driver), strings.ToLower(fleet), secret,
	}
}

// addEvent saves an event, in the text form of protobuf, for a station.
func addEvent(t *testing.T, database *sql.DB, stationId, text string) {
	t.Helper()

	body := new(pb.Event)
	check(t, prototext.Unmarshal([]byte(text), body))

	station, err := proto.Marshal(&shared.Event{
		EventId: "", StationId: stationId, ReceivedAt: nil, Body: nil,
	})
	check(t, err)

	own, err := proto.Marshal(body)
	check(t, err)

	payload := slices.Concat(station, own)

	_, err = database.ExecContext(t.Context(),
		`INSERT INTO event
			(subprotocol, payload, identity_key, operator_id, source)
			VALUES ($1, $2, lower($3), $4,
				gen_random_uuid()::text)`,
		subprotocol, payload, stationId, operator.DefaultID)
	check(t, err)
}

// fillPersonal adds rows with personal data to every table of the station.
func fillPersonal(t *testing.T, database *sql.DB, name string) {
	t.Helper()

	for _, statement := range slices.Concat(
		personalState(), personalTransactions(),
	) {
		_, err := database.ExecContext(
			t.Context(), statement, name, operator.DefaultID,
		)
		if err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}

	for _, event := range personalEvents() {
		addEvent(t, database, name, event)
	}
}

// personalState returns the statements that add the connection, the session
// and the state of a station.
func personalState() []string {
	return []string{
		`INSERT INTO station_connection
			(identity_key, identity, connection_id, gateway_id, boot_id,
			subprotocol, open, operator_id)
			VALUES (lower($1), $1, 'c', 'g', 'b', 'ocpp1.6', false, $2)`,
		`INSERT INTO station_session
			(identity_key, identity, connection_id, subprotocol, connected_at,
			call_timeout_ms, to_station, from_station, outbox, operator_id,
			revision)
			VALUES (lower($1), $1, 'c', '', now(), 0, 'null', '[]', '[]', $2,
				1)`,
		`INSERT INTO station_message_id
			(identity_key, connection_id, sender, message_id, operator_id)
			VALUES (lower($1), 'c', 1, 'm', $2)`,
		`INSERT INTO station_state
			(identity_key, identity, subprotocol, registration_status,
			boot_request, operator_id)
			VALUES (lower($1), $1, 'ocpp1.6',
			'Accepted', '{"chargePointVendor":"Vendor",
			"chargePointModel":"Model","chargeBoxSerialNumber":"secret",
			"chargePointSerialNumber":"secret","iccid":"secret",
			"imsi":"secret","meterSerialNumber":"secret"}', $2)`,
		`INSERT INTO connector_status
			(identity_key, subprotocol, connector_id, request, received_at,
			operator_id)
			VALUES (lower($1), 'ocpp1.6', 1,
			'{"connectorId":1,"errorCode":"NoError","status":"Available",
			"info":"secret","vendorErrorCode":"secret"}', now(), $2)`,
		`INSERT INTO connector_meter_value
			(identity_key, subprotocol, connector_id, request, operator_id)
			VALUES (lower($1), 'ocpp1.6', 1,
			'{"connectorId":1,"meterValue":[{"sampledValue":[
			{"value":"secret","format":"SignedData"}]}]}', $2)`,
	}
}

// personalTransactions returns the statements that add two transactions, the
// second one still open.
func personalTransactions() []string {
	return []string{
		`INSERT INTO transaction
			(identity_key, identity, subprotocol, transaction_id,
			start_request, start_response, stop_request, operator_id)
			VALUES (lower($1), $1, 'ocpp1.6', '41',
			'{"connectorId":1,"idTag":"DRIVER-7","meterStart":7,
			"timestamp":"2026-12-25T06:00:00Z"}',
			'{"idTagInfo":{"status":"Accepted","parentIdTag":"FLEET-9"},
			"transactionId":41}',
			'{"idTag":"driver-7","meterStop":1500,"transactionId":41,
			"timestamp":"2026-12-25T07:00:00Z"}', $2)`,
		`INSERT INTO transaction
			(identity_key, identity, subprotocol, transaction_id,
			start_request, start_response, stop_request, operator_id)
			VALUES (lower($1), $1, 'ocpp1.6', '42',
			'{"connectorId":1,"idTag":"DRIVER-7","meterStart":1500,
			"timestamp":"2026-12-25T08:00:00Z"}',
			'{"idTagInfo":{"status":"Accepted"},"transactionId":42}',
			'null', $2)`,
		`INSERT INTO transaction_meter_value
			(identity_key, subprotocol, transaction_id, position, request,
			operator_id)
			VALUES (lower($1), 'ocpp1.6', '41', 0, '{"connectorId":1}',
			$2),
			(lower($1), 'ocpp1.6', '41', 1, '{"connectorId":1,
			"meterValue":[{"sampledValue":[{"value":"9"},
			{"value":"secret","format":"SignedData"}]}]}', $2)`,
	}
}

// rowsOf returns the rows of table as lower case text, with the payload of
// an event as it is on the wire.
func rowsOf(t *testing.T, database *sql.DB, table string) []string {
	t.Helper()

	//nolint:gosec // table is a name of these tests
	query := "SELECT lower(" + table + "::text) FROM " + table
	if table == eventTable {
		query = `SELECT lower(event::text || encode(payload, 'escape'))
			FROM event`
	}

	rows, err := database.QueryContext(t.Context(), query)
	check(t, err)

	defer func() { check(t, rows.Close()) }()

	var found []string

	for rows.Next() {
		var row string

		check(t, rows.Scan(&row))
		found = append(found, row)
	}

	check(t, rows.Err())

	return found
}

// wantNoSecrets checks that no row of table holds a personal text.
func wantNoSecrets(t *testing.T, database *sql.DB, table string) {
	t.Helper()

	for _, row := range rowsOf(t, database, table) {
		if slices.ContainsFunc(secrets(), func(text string) bool {
			return strings.Contains(row, text)
		}) {
			t.Errorf("%s still holds %s", table, row)
		}
	}
}

// wantRESTEvents checks that the REST API can write every event, and that one
// of them holds each text.
func wantRESTEvents(t *testing.T, database *sql.DB, texts ...string) {
	t.Helper()

	log := postgres.NewEventLog(database, operator.DefaultID)

	found, err := log.After(t.Context(), "", allEvents)
	check(t, err)

	var all strings.Builder

	for _, event := range found {
		written, err := specjson.Marshal(event)
		check(t, err)

		_, err = all.Write(written)
		check(t, err)
	}

	for _, text := range texts {
		if !strings.Contains(all.String(), text) {
			t.Errorf("no event holds %s: %s", text, all.String())
		}
	}
}

// personalStation returns a database with one station and its history.
func personalStation(t *testing.T) (*sql.DB, *postgres.Stations) {
	t.Helper()

	database := testdb.Pool(t)
	store := postgres.NewStations(database, operator.DefaultID)

	check(t, store.Create(
		t.Context(), registry.New(identity).SetKey(keyHash(t)),
	))
	fillPersonal(t, database, identity)

	return database, store
}

// Delete keeps the history of the station, without its identity, its
// password and the personal data.
func TestStations_DeleteAnonymizes(t *testing.T) {
	t.Parallel()

	database, store := personalStation(t)

	history := []string{
		"station", stateTable, statusTable,
		valueTable, transactionTable, "transaction_meter_value",
		eventTable,
	}
	live := []string{
		"station_connection", sessionTable, messageTable,
	}

	before := map[string]int{}
	for _, table := range history {
		before[table] = len(rowsOf(t, database, table))
	}

	check(t, store.Delete(t.Context(), identity))

	for _, table := range slices.Concat(history, live) {
		// The tables of live have no entry in before, so they must be empty.
		got := len(rowsOf(t, database, table))
		if got != before[table] {
			t.Errorf("%s has %d rows, want %d", table, got, before[table])
		}

		wantNoSecrets(t, database, table)
	}

	// The source of an event holds a hash of it, which would give an idTag
	// back.
	var sources int

	check(t, database.QueryRowContext(
		t.Context(), "SELECT count(source) FROM event",
	).Scan(&sources))

	if sources != noRows {
		t.Errorf("%d events keep their source", sources)
	}
}

// Delete gives one driver one pseudonym in every transaction and event, and
// keeps the readings.
func TestStations_DeleteKeepsTheReadings(t *testing.T) {
	t.Parallel()

	database, store := personalStation(t)
	check(t, store.Delete(t.Context(), identity))

	var (
		pseudonym             string
		drivers, first, final int
	)

	check(t, database.QueryRowContext(t.Context(), `
		SELECT min(tag), count(DISTINCT tag), min(reading), max(reading)
		FROM (
			SELECT start_request->>'idTag' AS tag,
				(start_request->>'meterStart')::int AS reading
			FROM transaction
			UNION ALL
			SELECT stop_request->>'idTag', (stop_request->>'meterStop')::int
			FROM transaction
		) AS message`,
	).Scan(&pseudonym, &drivers, &first, &final))

	if drivers != oneRow || first != meterStart || final != meterStop {
		t.Errorf("%d drivers, readings %d to %d", drivers, first, final)
	}

	events := eventsAfter(t,
		postgres.NewEventLog(database, operator.DefaultID), "", allEvents,
		len(personalEvents()))

	tags := make([]string, noRows, len(events)+len(events))

	for _, event := range events {
		tags = append(tags, event.GetOcpp16().GetStartTransaction().GetIdTag(),
			event.GetOcpp16().GetStopTransaction().GetIdTag())
	}

	slices.Sort(tags)

	want := []string{"", pseudonym}
	if got := slices.Compact(tags); !slices.Equal(got, want) {
		t.Errorf("idTags of the events: %q, want %q", got, want)
	}
}

// Delete works through more events than one batch holds, and leaves the
// other stations alone.
func TestStations_DeleteManyEvents(t *testing.T) {
	t.Parallel()

	database := testdb.Pool(t)
	store := postgres.NewStations(database, operator.DefaultID)

	check(t, store.Create(t.Context(), registry.New(identity)))
	check(t, store.Create(t.Context(), registry.New(otherStation)))

	for range manyRows {
		addEvent(t, database, identity, connectedEvent)
	}

	check(t, store.Delete(t.Context(), identity))
	wantNoSecrets(t, database, eventTable)

	addEvent(t, database, otherStation, startEvent)
	fillPersonal(t, database, identity)

	check(t, store.Create(t.Context(), registry.New(identity)))
	check(t, store.Delete(t.Context(), identity))

	other := slices.DeleteFunc(rowsOf(t, database, eventTable),
		func(row string) bool {
			return !strings.Contains(row, strings.ToLower(otherStation))
		},
	)
	if len(other) != oneRow ||
		!strings.Contains(other[noRows], strings.ToLower(driver)) {
		t.Errorf("events of the other station: %q", other)
	}
}

// Delete works through more transactions, and more events of one transaction,
// than one batch holds. OCPP 2.0.1 allows a negative seqNo. It reads only a few
// rows for each one: without the index on the transaction id, it would read all
// of them each time.
func TestStations_DeleteManyTransactions(t *testing.T) {
	t.Parallel()

	const perRow = 50

	database := testdb.Pool(t)
	database.SetMaxOpenConns(oneRow)

	store := postgres.NewStations(database, operator.DefaultID)
	check(t, store.Create(t.Context(), registry.New(identity)))

	for _, statement := range []string{
		`INSERT INTO transaction
			(identity_key, identity, subprotocol, transaction_id,
			start_request, start_response, stop_request, operator_id)
			SELECT lower($1), $1, 'ocpp1.6', id::text,
			'{"connectorId":1,"idTag":"DRIVER-7","meterStart":7,
			"timestamp":"2026-12-25T06:00:00Z"}',
			'{"idTagInfo":{"status":"Accepted"},"transactionId":1}',
			'null', $2 FROM generate_series(1, $3::int) AS id`,
		`WITH started AS (INSERT INTO transaction
			(identity_key, identity, subprotocol, transaction_id,
			start_request, start_response, stop_request, operator_id)
			VALUES (lower($1), $1, 'ocpp2.0.1', 'T1', 'null', 'null', 'null',
			$2) RETURNING position)
			INSERT INTO transaction_event
			(transaction_position, seq_no, request)
			SELECT position, seq_no, '{"eventType":"Updated",
			"timestamp":"2026-12-25T06:00:00Z","triggerReason":"Authorized",
			"seqNo":1,"transactionInfo":{"transactionId":"T1"},
			"idToken":{"idToken":"DRIVER-7","type":"Central"}}'
			FROM started, generate_series(-1, $3::int) AS seq_no`,
	} {
		_, err := database.ExecContext(
			t.Context(), statement, identity, operator.DefaultID, manyRows,
		)
		check(t, err)
	}

	_, err := database.ExecContext(t.Context(), "ANALYZE")
	check(t, err)

	before := transactionsRead(t, database)

	check(t, store.Delete(t.Context(), identity))
	wantNoSecrets(t, database, transactionTable)
	wantNoSecrets(t, database, transactionEventTable)

	read := transactionsRead(t, database) - before
	if read > manyRows*perRow {
		t.Errorf("Delete read %d rows of %d transactions", read, manyRows)
	}
}

// transactionsRead returns how many rows of the table transaction were read. A
// connection counts them for itself, so database must have only one.
func transactionsRead(t *testing.T, database *sql.DB) int {
	t.Helper()

	_, err := database.ExecContext(
		t.Context(), "SELECT pg_stat_force_next_flush()",
	)
	check(t, err)

	var read int

	check(t, database.QueryRowContext(t.Context(), `
		SELECT coalesce(seq_tup_read, 0) + coalesce(idx_tup_fetch, 0)
		FROM pg_stat_user_tables WHERE relname = 'transaction'`,
	).Scan(&read))

	return read
}

// A deleted station is unknown, and its identity is free for a new one that
// starts without a history.
func TestStations_DeleteFreesTheIdentity(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	database, store := personalStation(t)
	check(t, store.Delete(ctx, identity))

	_, err := store.Station(ctx, identity)
	wantError(t, err, registry.ErrUnknownStation)
	wantError(t, store.Delete(ctx, identity), registry.ErrUnknownStation)
	wantError(t, store.Update(ctx, identity,
		func(station registry.Station) registry.Station { return station },
	), registry.ErrUnknownStation)

	listed, err := store.Stations(ctx, "", allEvents)
	check(t, err)

	if len(listed) != noRows {
		t.Errorf("Stations = %v, want none", listed)
	}

	check(t, store.Create(ctx, registry.New(identity)))

	_, err = postgres.NewStore16(database, operator.DefaultID).
		ChargePoint(ctx, identity)
	wantError(t, err, store16.ErrNotFound)
}

// Delete sends few statements, however many transactions, events and signed
// meter values the station has.
func TestStations_DeleteStatements(t *testing.T) {
	t.Parallel()

	const (
		transactions = 1000
		limit        = 100
	)

	ctx := t.Context()
	database, counter := testdb.Traced(t)
	store := postgres.NewStations(database, operator.DefaultID)
	check(t, store.Create(ctx, registry.New(identity)))

	for _, query := range []string{
		`INSERT INTO transaction
		(identity_key, identity, operator_id, subprotocol, transaction_id,
		start_request, start_response, stop_request)
		SELECT lower($1), $1, $2, version, id::text, '{"idTag":"DRIVER-7"}',
		'{"idTagInfo":{"parentIdTag":"DRIVER-8"}}', 'null'
		FROM generate_series(1, $3::int) AS id,
		unnest(ARRAY['ocpp1.6', 'ocpp2.0.1']) AS version`,
		`INSERT INTO transaction_event (transaction_position, seq_no, request)
		SELECT position, seq_no, '{"idToken":{"idToken":"DRIVER-7"}}'
		FROM transaction, generate_series(1, 2) AS seq_no
		WHERE subprotocol = 'ocpp2.0.1' AND identity = $1
		AND operator_id = $2 AND $3 > 0`,
		`INSERT INTO transaction_meter_value
		(identity_key, operator_id, subprotocol, transaction_id, position,
		request)
		SELECT lower($1), $2, 'ocpp1.6', id::text, 0,
		'{"sampledValue":[{"format":"SignedData","value":"DRIVER-7"}]}'
		FROM generate_series(1, $3::int) AS id`,
	} {
		_, err := database.ExecContext(
			ctx, query, identity, operator.DefaultID, transactions,
		)
		check(t, err)
	}

	counter.Reset()
	check(t, store.Delete(ctx, identity))

	if sent := counter.Count(); sent > limit {
		t.Errorf("Delete sent %d statements, want at most %d", sent, limit)
	}

	for _, table := range []string{
		transactionTable, transactionEventTable, "transaction_meter_value",
	} {
		if slices.ContainsFunc(rowsOf(t, database, table),
			func(row string) bool {
				return strings.Contains(strings.ToLower(row), "driver-")
			}) {
			t.Errorf("%s still holds an idTag", table)
		}
	}
}
