//go:build !unit && !functional

package postgres_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"strconv"
	"sync"
	"testing"
	"time"

	own "github.com/evcorehq/ocpp/grpc16/events"
	"github.com/evcorehq/ocpp/grpcapi/events"
	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/ocpp/postgres"
	"github.com/evcorehq/ocpp16/chargepoint"
	domain "github.com/evcorehq/ocpp16/events"
	"github.com/evcorehq/ocpp16/transaction"
	"github.com/evcorehq/ocpp16messages/diagnosticsstatusnotification"
	"github.com/evcorehq/ocpp16messages/firmwarestatusnotification"
	"github.com/evcorehq/ocpp16messages/starttransaction"
	shared "github.com/evcorehq/ocppapi/events"
	pb "github.com/evcorehq/ocppapi/ocpp16/events"
	"github.com/evcorehq/ocppcore/engine"
	"github.com/evcorehq/ocppcore/registry"
	"github.com/evcorehq/testkit/testdb"
)

const (
	noEvents  = 0
	noNanos   = 0
	oneEvent  = 1
	twoEvents = 2
	allEvents = 1000

	// goingAway is the close code 1001 (RFC 6455 section 7.4.1).
	goingAway = 1001

	// receivedSeconds is 2026-12-25T10:00:00Z in Unix time.
	receivedSeconds = 1798192800
)

func record(t *testing.T, event domain.Event) domain.Record {
	t.Helper()

	return domain.Record{Event: event, ReceivedAt: received(t)}
}

// registerStation puts a station in the registry.
func registerStation(t *testing.T, database *sql.DB, stationID string) {
	t.Helper()

	check(t, postgres.NewStations(database, operator.DefaultID).
		Create(t.Context(), registry.New(stationID)))
}

func connected(t *testing.T) domain.Record {
	t.Helper()

	return record(t, chargepoint.Connected{
		Identity: identity, Subprotocol: subprotocol,
	})
}

// eventsAfter returns the events of log after the one with the given id.
func eventsAfter(
	t *testing.T,
	log events.Log,
	eventId string,
	limit, want int,
) []*shared.Event {
	t.Helper()

	got, err := log.After(t.Context(), eventId, limit)
	check(t, err)

	if len(got) != want {
		t.Fatalf("After(%q) = %v, want %d events", eventId, got, want)
	}

	return got
}

// Each save writes its events, and the log gives them in order.
func TestEventLog(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	database := testdb.Pool(t)
	charge := postgres.NewStore16(database, operator.DefaultID)
	log := postgres.NewEventLog(database, operator.DefaultID)

	registerStation(t, database, identity)
	eventsAfter(t, log, "", allEvents, noEvents)

	// The queue can deliver a Connect twice.
	check(t, charge.SaveConnectionEvent(ctx, connectionOne, connected(t)))
	check(t, charge.SaveConnectionEvent(ctx, connectionOne, connected(t)))

	started, event := transaction.Start(
		identity,
		message[starttransaction.Req](t, startReq),
		message[starttransaction.Conf](t, startConf),
	)
	check(t, charge.SaveTransaction(ctx, started, record(t, event)))

	closed := record(t, chargepoint.Disconnected{
		Identity: identity, Code: goingAway, Reason: "",
	})
	check(t, charge.SaveChargePoint(
		ctx, chargepoint.New(identity), closed, closed,
	))

	first := eventsAfter(t, log, "", oneEvent, oneEvent)[noEvents]
	if first.GetOcpp16().GetConnected().GetSubprotocol() != subprotocol ||
		first.GetStationId() != identity ||
		!first.GetReceivedAt().AsTime().Equal(received(t)) {
		t.Errorf("first event = %v, want Connected", first)
	}

	second := eventsAfter(
		t, log, first.GetEventId(), oneEvent, oneEvent,
	)[noEvents]
	if second.GetOcpp16().GetStartTransaction().GetTransactionId() != oneEvent {
		t.Errorf("second event = %v, want StartTransaction", second)
	}

	rest := eventsAfter(t, log, second.GetEventId(), allEvents, twoEvents)
	last := rest[oneEvent].GetEventId()
	eventsAfter(t, log, last, allEvents, noEvents)
}

// The progress of a diagnostics upload and of a firmware update changes no
// state of the Charge Point, and still reaches the log (OCPP 1.6, sections
// 4.4 and 4.5).
func TestEventLog_ProgressReports(t *testing.T) {
	t.Parallel()

	database := testdb.Pool(t)

	check(t, postgres.NewStore16(database, operator.DefaultID).SaveChargePoint(
		t.Context(), chargepoint.New(identity),
		record(t, chargepoint.DiagnosticsStatusReported{
			Identity: identity,
			Request: message[diagnosticsstatusnotification.Req](
				t, `{"status":"Uploaded"}`,
			),
		}),
		record(t, chargepoint.FirmwareStatusReported{
			Identity: identity,
			Request: message[firmwarestatusnotification.Req](
				t, `{"status":"Installed"}`,
			),
		}),
	))

	got := eventsAfter(
		t, postgres.NewEventLog(database, operator.DefaultID),
		"", allEvents, twoEvents,
	)

	upload := got[noEvents].GetOcpp16().
		GetDiagnosticsStatusNotification().
		GetStatus()
	if upload != pb.DiagnosticsStatus_DIAGNOSTICS_STATUS_UPLOADED {
		t.Errorf("first event = %v, want Uploaded", got[noEvents])
	}

	update := got[oneEvent].GetOcpp16().
		GetFirmwareStatusNotification().
		GetStatus()
	if update != pb.FirmwareStatus_FIRMWARE_STATUS_INSTALLED {
		t.Errorf("second event = %v, want Installed", got[oneEvent])
	}
}

// A refused Call reaches the log with its Payload, byte for byte (ADR 0036).
func TestEventLog_CallRefused(t *testing.T) {
	t.Parallel()

	const payload = `{"idTag": "T1", "vendorNote": "\u0000"}`

	database := testdb.Pool(t)

	check(t, postgres.NewStore16(database, operator.DefaultID).SaveChargePoint(
		t.Context(), chargepoint.New(identity),
		record(t, chargepoint.CallRefused{
			Identity: identity, Action: "Authorize", UniqueId: "7",
			ErrorCode: "FormationViolation", ErrorDescription: "vendorNote",
			Payload: json.RawMessage(payload),
		}),
	))

	got := eventsAfter(
		t, postgres.NewEventLog(database, operator.DefaultID),
		"", allEvents, oneEvent,
	)[noEvents].GetOcpp16().GetCallRefused()
	if got.GetAction() != "Authorize" || got.GetPayload() != payload {
		t.Errorf("event = %v, want the refused Authorize", got)
	}
}

func TestEventLog_InvalidEventId(t *testing.T) {
	t.Parallel()

	log := postgres.NewEventLog(testdb.Pool(t), operator.DefaultID)

	// The log is empty, so it never gave the id 7.
	for _, eventId := range []string{"abc", "-1", "0", "7"} {
		_, err := log.After(t.Context(), eventId, allEvents)
		wantError(t, err, events.ErrInvalidEventId)
	}
}

// The log refuses an id that it never gave also when it has events with a
// higher id.
func TestEventLog_UnknownIdBeforeEvents(t *testing.T) {
	t.Parallel()

	database := testdb.Pool(t)
	addEvent(t, database, identity, connectedEvent)

	last := eventsAfter(
		t, postgres.NewEventLog(database, operator.DefaultID),
		"", allEvents, oneEvent,
	)[noEvents].GetEventId()

	_, err := database.ExecContext(t.Context(), `
		INSERT INTO operator (operator_id, name, slug)
		VALUES ('other', 'Other', 'other')`)
	check(t, err)

	_, err = database.ExecContext(t.Context(), `
		INSERT INTO event (operator_id, identity_key, subprotocol, payload)
		SELECT 'other', identity_key, subprotocol, payload FROM event`)
	check(t, err)

	log := postgres.NewEventLog(database, "other")

	_, err = log.After(t.Context(), last, allEvents)
	wantError(t, err, events.ErrInvalidEventId)
}

type otherEvent struct{}

func (otherEvent) EventName() string { return "Other" }

// An event that the Events API has no message for stops the save, so the
// change is not saved without its event.
func TestStore16_UnknownEvent(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	charge := postgres.NewStore16(testdb.Pool(t), operator.DefaultID)
	other := record(t, otherEvent{})

	err := charge.SaveChargePoint(ctx, chargepoint.New(identity), other)
	wantError(t, err, own.ErrUnknownEvent)

	_, err = charge.ChargePoint(ctx, identity)
	if err == nil {
		t.Error("the Charge Point was saved without its event")
	}

	err = charge.SaveConnectionEvent(ctx, connectionOne, other)
	wantError(t, err, own.ErrUnknownEvent)
}

// save writes count events of one station, each in its own transaction.
func save(
	ctx context.Context,
	charge *postgres.Store16,
	name chargepoint.Identity,
	event domain.Record,
	count int,
) error {
	for range count {
		err := charge.SaveChargePoint(ctx, chargepoint.New(name), event)
		if err != nil {
			return err //nolint:wrapcheck // a test helper
		}
	}

	return nil
}

// A reader that follows the log while many stations write misses no event:
// an event never shows up before one that the reader has already passed.
func TestEventLog_ConcurrentWriters(t *testing.T) {
	t.Parallel()

	const (
		writers = 8
		each    = 40
		total   = writers * each

		readLimit = 20 * time.Second
	)

	ctx := t.Context()
	database := testdb.Pool(t)
	charge := postgres.NewStore16(database, operator.DefaultID)
	log := postgres.NewEventLog(database, operator.DefaultID)
	event := connected(t)
	errs := make([]error, writers)

	var group sync.WaitGroup

	for writer := range writers {
		group.Go(func() {
			name := chargepoint.Identity("CP" + strconv.Itoa(writer))
			errs[writer] = save(ctx, charge, name, event, each)
		})
	}

	seen := noEvents
	last := ""

	for deadline := time.Now().Add(readLimit); seen < total &&
		time.Now().Before(deadline); {
		batch, err := log.After(ctx, last, allEvents)
		check(t, err)

		for _, got := range batch {
			seen++
			last = got.GetEventId()
		}
	}

	group.Wait()
	check(t, errors.Join(errs...))

	if seen != total {
		t.Errorf("the reader saw %d events, want %d", seen, total)
	}
}

func TestEventLog_Faults(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	closed := closedDatabase(t)

	_, err := postgres.NewEventLog(closed, operator.DefaultID).
		After(ctx, "", allEvents)
	wantFault(t, err)

	wantFault(t, postgres.NewStore16(
		closed, operator.DefaultID,
	).SaveConnectionEvent(
		ctx, connectionOne, connected(t),
	))

	database := testdb.Pool(t)

	_, err = database.ExecContext(ctx,
		`INSERT INTO event (subprotocol, payload, operator_id)
			VALUES ('ocpp1.6', '\xff', $1)`, operator.DefaultID)
	check(t, err)

	_, err = postgres.NewEventLog(database, operator.DefaultID).
		After(ctx, "", allEvents)
	wantFault(t, err)
}

// oldEvents are the payloads of events that v0.5.0 stored, when each OCPP
// version had its own Events API.
func oldEvents() map[string]string {
	const start = "\x12\x05CP001\x1a\x06\b\xa0\xfd\xb8\xd9\x06\""

	return map[string]string{
		engine.OCPP16:  start + "\t\n\aocpp1.6",
		engine.OCPP201: start + "\v\n\tocpp2.0.1",
		engine.OCPP21:  start + "\t\n\aocpp2.1",
	}
}

// pointID is the station of the stored events.
const pointID = "CP001"

// One log has the events of every OCPP version, each in its own form. An event
// of an older release stays valid.
func TestEventLog_everyVersion(t *testing.T) {
	t.Parallel()

	database := testdb.Pool(t)
	order := []string{engine.OCPP201, engine.OCPP16, engine.OCPP21}

	for _, version := range order {
		_, err := database.ExecContext(t.Context(),
			`INSERT INTO event (subprotocol, payload, identity_key,
				operator_id) VALUES ($1, $2, 'cp001', $3)`,
			version, []byte(oldEvents()[version]), operator.DefaultID)
		check(t, err)
	}

	log := postgres.NewEventLog(database, operator.DefaultID)

	for index, event := range eventsAfter(
		t, log, "", allEvents, len(order),
	) {
		got := map[string]string{
			engine.OCPP16: event.GetOcpp16().GetConnected().GetSubprotocol(),
			engine.OCPP201: event.GetOcpp201().GetConnected().
				GetSubprotocol(),
			engine.OCPP21: event.GetOcpp21().GetConnected().GetSubprotocol(),
		}

		want := map[string]string{
			engine.OCPP16: "", engine.OCPP201: "", engine.OCPP21: "",
		}
		want[order[index]] = order[index]

		if !maps.Equal(got, want) || event.GetStationId() != pointID ||
			event.GetReceivedAt().GetSeconds() != receivedSeconds {
			t.Errorf("event %d = %v, want one of %s", index, event,
				order[index])
		}
	}
}

// Another release may read the events that this one stores, so the form does
// not change.
func TestEventLog_storedForm(t *testing.T) {
	t.Parallel()

	database := testdb.Pool(t)
	event := domain.Record{
		Event: chargepoint.Connected{
			Identity: pointID, Subprotocol: engine.OCPP16,
		},
		ReceivedAt: time.Unix(receivedSeconds, noNanos),
	}

	registerStation(t, database, pointID)
	check(t, postgres.NewStore16(database, operator.DefaultID).
		SaveConnectionEvent(t.Context(), connectionOne, event))

	var payload []byte

	check(t, database.QueryRowContext(
		t.Context(), "SELECT payload FROM event",
	).Scan(&payload))

	if want := oldEvents()[engine.OCPP16]; string(payload) != want {
		t.Errorf("payload %q, want %q", payload, want)
	}
}

// A row of an unknown OCPP version is a fault, not a gap in the stream.
func TestEventLog_unknownVersion(t *testing.T) {
	t.Parallel()

	database := testdb.Pool(t)

	_, err := database.ExecContext(t.Context(),
		`INSERT INTO event (subprotocol, payload, operator_id)
			VALUES ('ocpp3.0', '', $1)`, operator.DefaultID)
	check(t, err)

	_, err = postgres.NewEventLog(database, operator.DefaultID).
		After(t.Context(), "", allEvents)
	wantFault(t, err)
}
