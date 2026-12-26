package postgres

import (
	"context"
	"fmt"
	"strconv"

	"github.com/evcorehq/ocpp/postgres/gen"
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

// eventLog reads the events of one OCPP version from the table event. E is
// the Event message of its Events API.
//
// The engine keeps every event for ever. The events of a deleted station stay
// too, without its personal data (docs/adr/0033).
type eventLog[E proto.Message] struct {
	scope

	// errInvalidId is the error of the Events API for an id that the log
	// never gave.
	errInvalidId error
	// newEvent returns an empty event with the id.
	newEvent    func(eventId string) E
	subprotocol string
}

// After returns the first events after the event with the given id, and no
// more than limit. An empty id starts with the oldest event.
func (l *eventLog[E]) After(
	ctx context.Context,
	eventId string,
	limit int,
) ([]E, error) {
	last, err := l.parseId(eventId)
	if err != nil {
		return nil, err
	}

	rows, err := l.queries().ListEventsAfter(
		ctx, gen.ListEventsAfterParams{
			OperatorID:  l.operatorID,
			EventID:     last,
			Subprotocol: l.subprotocol,
			MaxEvents:   int32(limit), //nolint:gosec // a batch size
		},
	)
	if err != nil {
		return nil, fmt.Errorf("postgres: list events: %w", err)
	}

	if len(rows) == noRows {
		return nil, l.checkId(ctx, last)
	}

	return l.fromRows(rows)
}

// checkId returns an error when the log never gave eventId. A CSMS that kept
// the id of another database would wait for ever otherwise.
func (l *eventLog[E]) checkId(ctx context.Context, eventId int64) error {
	if eventId == oldestEvent {
		return nil
	}

	given, err := l.queries().HasEvent(ctx, gen.HasEventParams{
		OperatorID:  l.operatorID,
		EventID:     eventId,
		Subprotocol: l.subprotocol,
	})
	if err != nil {
		return fmt.Errorf("postgres: find event: %w", err)
	}

	if !given {
		return fmt.Errorf("postgres: event %d: %w", eventId, l.errInvalidId)
	}

	return nil
}

// parseId returns the event_id of an event id of the Events API. An empty one
// is before the oldest event.
func (l *eventLog[E]) parseId(eventId string) (int64, error) {
	if eventId == "" {
		return oldestEvent, nil
	}

	parsed, err := strconv.ParseInt(eventId, decimal, bits64)
	if err != nil || parsed <= oldestEvent {
		return oldestEvent, fmt.Errorf(
			"postgres: event %q: %w", eventId, l.errInvalidId,
		)
	}

	return parsed, nil
}

func (l *eventLog[E]) fromRows(rows []gen.ListEventsAfterRow) ([]E, error) {
	found := make([]E, len(rows))

	for index, row := range rows {
		event := l.newEvent(strconv.FormatInt(row.EventID, decimal))

		// The stored form has no id, so the merge keeps the one of event.
		var options proto.UnmarshalOptions

		options.Merge = true

		err := options.Unmarshal(row.Payload, event)
		if err != nil {
			return nil, fmt.Errorf(
				"postgres: decode event %d: %w", row.EventID, err,
			)
		}

		found[index] = event
	}

	return found, nil
}

// storedEvent is a row of the table event before it has an id.
type storedEvent struct {
	identity    string
	subprotocol string
	// name is the name of the domain event.
	name    string
	payload []byte
}

// saveConnectionEvent saves the event of a connection that opened or closed,
// once: a second event with the same name for the same connection changes
// nothing, because the queue can deliver its message twice.
func saveConnectionEvent(
	ctx context.Context,
	rows scope,
	connectionID string,
	event storedEvent,
) error {
	return rows.inTransaction(ctx, func(queries scopedQueries) error {
		err := lockEvents(ctx, queries)
		if err != nil {
			return err
		}

		err = queries.AddEventOnce(ctx, gen.AddEventOnceParams{
			OperatorID:  queries.operatorID,
			Identity:    event.identity,
			Subprotocol: event.subprotocol,
			Source:      event.name + " " + connectionID,
			Payload:     event.payload,
		})
		if err != nil {
			return fmt.Errorf(wrapAddEvent, err)
		}

		return nil
	})
}

// addEvents adds the events of records to the outbox. It is the last step of
// its transaction, so that the other writers wait only for the commit.
func addEvents[R any](
	ctx context.Context,
	queries scopedQueries,
	records []R,
	encode func(R) (storedEvent, error),
) error {
	if len(records) == noRows {
		return nil
	}

	err := lockEvents(ctx, queries)
	if err != nil {
		return err
	}

	for _, record := range records {
		event, err := encode(record)
		if err != nil {
			return err
		}

		err = queries.AddEvent(ctx, gen.AddEventParams{
			OperatorID:  queries.operatorID,
			Identity:    event.identity,
			Subprotocol: event.subprotocol,
			Payload:     event.payload,
		})
		if err != nil {
			return fmt.Errorf(wrapAddEvent, err)
		}
	}

	return nil
}

// wrapAddEvent is the error format of an event that was not added.
const wrapAddEvent = "postgres: add event: %w"

func lockEvents(ctx context.Context, queries scopedQueries) error {
	err := queries.LockEvents(ctx, eventLock)
	if err != nil {
		return fmt.Errorf("postgres: lock events: %w", err)
	}

	return nil
}

// encodeEvent returns the stored form of an event of an Events API.
func encodeEvent(event proto.Message) ([]byte, error) {
	payload, err := proto.Marshal(event)
	if err != nil {
		return nil, fmt.Errorf("postgres: encode event: %w", err)
	}

	return payload, nil
}
