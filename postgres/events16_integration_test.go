//go:build !unit && !functional

package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/ocpp/postgres"
	"github.com/evcorehq/ocpp16/chargepoint"
	domain "github.com/evcorehq/ocpp16/events"
	"github.com/evcorehq/ocpp16/grpc/events"
	"github.com/evcorehq/ocpp16/transaction"
	"github.com/evcorehq/ocpp16messages/diagnosticsstatusnotification"
	"github.com/evcorehq/ocpp16messages/firmwarestatusnotification"
	"github.com/evcorehq/ocpp16messages/starttransaction"
	pb "github.com/evcorehq/ocppapi/ocpp16/events"
	"github.com/evcorehq/testkit/testdb"
)

const (
	noEvents  = 0
	oneEvent  = 1
	twoEvents = 2
	allEvents = 1000

	// goingAway is the close code 1001 (RFC 6455 section 7.4.1).
	goingAway = 1001
)

func record(t *testing.T, event domain.Event) domain.Record {
	t.Helper()

	return domain.Record{Event: event, ReceivedAt: received(t)}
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
) []*pb.Event {
	t.Helper()

	got, err := log.After(t.Context(), eventId, limit)
	check(t, err)

	if len(got) != want {
		t.Fatalf("After(%q) = %v, want %d events", eventId, got, want)
	}

	return got
}

// Each save writes its events, and the log gives them in order.
func TestEventLog16(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	database := testdb.Pool(t)
	charge := postgres.NewStore16(database, operator.DefaultID)
	log := postgres.NewEventLog16(database, operator.DefaultID)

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
	if first.GetConnected().GetSubprotocol() != subprotocol ||
		first.GetStationId() != identity ||
		!first.GetReceivedAt().AsTime().Equal(received(t)) {
		t.Errorf("first event = %v, want Connected", first)
	}

	second := eventsAfter(
		t, log, first.GetEventId(), oneEvent, oneEvent,
	)[noEvents]
	if second.GetStartTransaction().GetTransactionId() != oneEvent {
		t.Errorf("second event = %v, want StartTransaction", second)
	}

	rest := eventsAfter(t, log, second.GetEventId(), allEvents, twoEvents)
	last := rest[oneEvent].GetEventId()
	eventsAfter(t, log, last, allEvents, noEvents)
}

// The progress of a diagnostics upload and of a firmware update changes no
// state of the Charge Point, and still reaches the log (OCPP 1.6, sections
// 4.4 and 4.5).
func TestEventLog16_ProgressReports(t *testing.T) {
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
		t, postgres.NewEventLog16(database, operator.DefaultID),
		"", allEvents, twoEvents,
	)

	upload := got[noEvents].GetDiagnosticsStatusNotification().GetStatus()
	if upload != pb.DiagnosticsStatus_DIAGNOSTICS_STATUS_UPLOADED {
		t.Errorf("first event = %v, want Uploaded", got[noEvents])
	}

	update := got[oneEvent].GetFirmwareStatusNotification().GetStatus()
	if update != pb.FirmwareStatus_FIRMWARE_STATUS_INSTALLED {
		t.Errorf("second event = %v, want Installed", got[oneEvent])
	}
}

// A refused Call reaches the log with its Payload, byte for byte (ADR 0036).
func TestEventLog16_CallRefused(t *testing.T) {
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
		t, postgres.NewEventLog16(database, operator.DefaultID),
		"", allEvents, oneEvent,
	)[noEvents].GetCallRefused()
	if got.GetAction() != "Authorize" || got.GetPayload() != payload {
		t.Errorf("event = %v, want the refused Authorize", got)
	}
}

func TestEventLog16_InvalidEventId(t *testing.T) {
	t.Parallel()

	log := postgres.NewEventLog16(testdb.Pool(t), operator.DefaultID)

	// The log is empty, so it never gave the id 7.
	for _, eventId := range []string{"abc", "-1", "0", "7"} {
		_, err := log.After(t.Context(), eventId, allEvents)
		wantError(t, err, events.ErrInvalidEventId)
	}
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
	wantError(t, err, events.ErrUnknownEvent)

	_, err = charge.ChargePoint(ctx, identity)
	if err == nil {
		t.Error("the Charge Point was saved without its event")
	}

	err = charge.SaveConnectionEvent(ctx, connectionOne, other)
	wantError(t, err, events.ErrUnknownEvent)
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
func TestEventLog16_ConcurrentWriters(t *testing.T) {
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
	log := postgres.NewEventLog16(database, operator.DefaultID)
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

func TestEventLog16_Faults(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	closed := closedDatabase(t)

	_, err := postgres.NewEventLog16(closed, operator.DefaultID).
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

	_, err = postgres.NewEventLog16(database, operator.DefaultID).
		After(ctx, "", allEvents)
	wantFault(t, err)
}
