package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"

	"github.com/evcorehq/ocpp/postgres/gen"
	domain "github.com/evcorehq/ocpp16/events"
	"github.com/evcorehq/ocpp16/grpc/events"
	"github.com/evcorehq/ocpp16/session"
	pb "github.com/evcorehq/ocppapi/ocpp16/events"
	"google.golang.org/protobuf/proto"
)

// eventLock is the key of the advisory lock that the writers of the table
// event hold: "ocppevnt" in ASCII.
const eventLock = 0x6f63707065766e74

// oldestEvent is the event_id before the first one.
const oldestEvent = 0

// The number system of an event id.
const (
	decimal = 10
	bits64  = 64
)

// EventLog16 is the [events.Log] of the OCPP 1.6 Events API on the table
// event, which [Store16] writes. Build it with [NewEventLog16]. It is safe
// for concurrent use.
//
// Proposal: the engine keeps every event. How long it keeps them is a
// setting that the closed list (docs/adr/0022) does not have yet.
type EventLog16 struct {
	database *sql.DB
}

var _ events.Log = (*EventLog16)(nil)

// NewEventLog16 returns the event log of OCPP 1.6 on database.
func NewEventLog16(database *sql.DB) *EventLog16 {
	return &EventLog16{database: database}
}

// After implements [events.Log].
func (l *EventLog16) After(
	ctx context.Context,
	eventId string,
	limit int,
) ([]*pb.Event, error) {
	last, err := parseEventId(eventId)
	if err != nil {
		return nil, err
	}

	rows, err := gen.New(l.database).ListEventsAfter(
		ctx, gen.ListEventsAfterParams{
			EventID:     last,
			Subprotocol: session.Subprotocol,
			MaxEvents:   int32(limit), //nolint:gosec // a batch size
		},
	)
	if err != nil {
		return nil, fmt.Errorf("postgres: list events: %w", err)
	}

	if len(rows) == noRows {
		return nil, l.checkEventId(ctx, last)
	}

	return fromEventRows(rows)
}

// checkEventId returns an error when the log never gave eventId. A CSMS that
// kept the id of another database would wait for ever otherwise.
func (l *EventLog16) checkEventId(ctx context.Context, eventId int64) error {
	if eventId == oldestEvent {
		return nil
	}

	given, err := gen.New(l.database).HasEvent(ctx, gen.HasEventParams{
		EventID:     eventId,
		Subprotocol: session.Subprotocol,
	})
	if err != nil {
		return fmt.Errorf("postgres: find event: %w", err)
	}

	if !given {
		return fmt.Errorf(
			"postgres: event %d: %w", eventId, events.ErrInvalidEventId,
		)
	}

	return nil
}

// parseEventId returns the event_id of an event id of the Events API. An
// empty one is before the oldest event.
func parseEventId(eventId string) (int64, error) {
	if eventId == "" {
		return oldestEvent, nil
	}

	parsed, err := strconv.ParseInt(eventId, decimal, bits64)
	if err != nil || parsed <= oldestEvent {
		return oldestEvent, fmt.Errorf(
			"postgres: event %q: %w", eventId, events.ErrInvalidEventId,
		)
	}

	return parsed, nil
}

func fromEventRows(rows []gen.ListEventsAfterRow) ([]*pb.Event, error) {
	found := make([]*pb.Event, len(rows))

	for index, row := range rows {
		event := new(pb.Event)

		err := proto.Unmarshal(row.Payload, event)
		if err != nil {
			return nil, fmt.Errorf(
				"postgres: decode event %d: %w", row.EventID, err,
			)
		}

		event.EventId = strconv.FormatInt(row.EventID, decimal)
		found[index] = event
	}

	return found, nil
}

// SaveConnectionEvent saves the event of a connection that opened or closed,
// once: a second event with the same name for the same connection changes
// nothing, because the queue can deliver its message twice.
func (s *Store16) SaveConnectionEvent(
	ctx context.Context,
	connectionID string,
	record domain.Record,
) error {
	event, payload, err := encodeEvent16(record)
	if err != nil {
		return err
	}

	return inTransaction(ctx, s.database, func(queries *gen.Queries) error {
		err := lockEvents(ctx, queries)
		if err != nil {
			return err
		}

		err = queries.AddEventOnce(ctx, gen.AddEventOnceParams{
			Identity:    event.GetStationId(),
			Subprotocol: session.Subprotocol,
			Source:      record.Event.EventName() + " " + connectionID,
			Payload:     payload,
		})
		if err != nil {
			return fmt.Errorf("postgres: add event: %w", err)
		}

		return nil
	})
}

// addEvents16 adds the events to the outbox. It is the last step of its
// transaction, so that the other writers wait only for the commit.
func addEvents16(
	ctx context.Context,
	queries *gen.Queries,
	records []domain.Record,
) error {
	if len(records) == noRows {
		return nil
	}

	err := lockEvents(ctx, queries)
	if err != nil {
		return err
	}

	for _, record := range records {
		err = addEvent16(ctx, queries, record)
		if err != nil {
			return err
		}
	}

	return nil
}

func addEvent16(
	ctx context.Context,
	queries *gen.Queries,
	record domain.Record,
) error {
	event, payload, err := encodeEvent16(record)
	if err != nil {
		return err
	}

	err = queries.AddEvent(ctx, gen.AddEventParams{
		Identity:    event.GetStationId(),
		Subprotocol: session.Subprotocol,
		Payload:     payload,
	})
	if err != nil {
		return fmt.Errorf("postgres: add event: %w", err)
	}

	return nil
}

func lockEvents(ctx context.Context, queries *gen.Queries) error {
	err := queries.LockEvents(ctx, eventLock)
	if err != nil {
		return fmt.Errorf("postgres: lock events: %w", err)
	}

	return nil
}

// encodeEvent16 returns an event with its stored form.
func encodeEvent16(record domain.Record) (*pb.Event, []byte, error) {
	event, err := events.NewEvent(record)
	if err != nil {
		return nil, nil, fmt.Errorf("postgres: %w", err)
	}

	payload, err := proto.Marshal(event)
	if err != nil {
		return nil, nil, fmt.Errorf("postgres: encode event: %w", err)
	}

	return event, payload, nil
}
