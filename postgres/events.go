package postgres

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/evcorehq/ocpp/grpcapi/events"
	"github.com/evcorehq/ocpp/postgres/gen"
	pb "github.com/evcorehq/ocppapi/events"
	events16 "github.com/evcorehq/ocppapi/ocpp16/events"
	events201 "github.com/evcorehq/ocppapi/ocpp201/events"
	events21 "github.com/evcorehq/ocppapi/ocpp21/events"
	"github.com/evcorehq/ocppcore/engine"
	"github.com/evcorehq/ocppcore/registry"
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

// EventLog is the [github.com/evcorehq/ocpp/grpcapi/events.Log] of the Events
// API on the table event, which [Store16], [Store201] and [Store21] write. It
// has the events of every OCPP version, in the order the stores saved them.
// Build it with [NewEventLog]. It is safe for concurrent use.
//
// The engine keeps every event for ever. The events of a deleted station stay
// too, without its personal data (docs/adr/0033).
type EventLog struct {
	scope
}

var _ events.Log = (*EventLog)(nil)

// NewEventLog returns the event log on database for the operator with the id.
func NewEventLog(database *sql.DB, operatorID string) *EventLog {
	return &EventLog{
		scope: scope{database: database, operatorID: operatorID},
	}
}

// After implements [github.com/evcorehq/ocpp/grpcapi/events.Log].
func (l *EventLog) After(
	ctx context.Context,
	eventId string,
	limit int,
) ([]*pb.Event, error) {
	last, err := parseEventId(eventId)
	if err != nil {
		return nil, err
	}

	err = l.checkId(ctx, last)
	if err != nil {
		return nil, err
	}

	rows, err := l.queries().ListEventsAfter(
		ctx, gen.ListEventsAfterParams{
			OperatorID: l.operatorID,
			EventID:    last,
			MaxEvents:  int32(limit), //nolint:gosec // a batch size
		},
	)
	if err != nil {
		return nil, fmt.Errorf("postgres: list events: %w", err)
	}

	return fromEventRows(rows)
}

// checkId returns an error when the log never gave eventId. A CSMS that kept
// the id of another database would miss events otherwise, or wait for ever.
func (l *EventLog) checkId(ctx context.Context, eventId int64) error {
	if eventId == oldestEvent {
		return nil
	}

	given, err := l.queries().HasEvent(ctx, gen.HasEventParams{
		OperatorID: l.operatorID,
		EventID:    eventId,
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

// parseEventId returns the event_id of an event id of the Events API. An empty
// one is before the oldest event.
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
		event, _, err := decodeEvent(row.Subprotocol, row.Payload)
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

// errSubprotocol reports an event of an OCPP version that the Events API does
// not have.
var errSubprotocol = errors.New("no event of a known OCPP version")

// The stored form of an event is one message with the fields of two: the
// station and the time of the shared Event, and the body of the Event of the
// OCPP version. The two never use the same field number. This is the form in
// which each version had its own Events API, so the events of that time stay
// valid. The row holds the id.

// decodeEvent returns the event in payload, without its id, and the part of it
// that has the form of the OCPP version.
//
//nolint:ireturn // each version has its own message
func decodeEvent(
	subprotocol string,
	payload []byte,
) (*pb.Event, proto.Message, error) {
	event := new(pb.Event)

	// Each of the two messages leaves out the fields of the other one.
	var options proto.UnmarshalOptions

	options.DiscardUnknown = true

	err := options.Unmarshal(payload, event)
	if err != nil {
		return nil, nil, err //nolint:wrapcheck // the caller names the event
	}

	body, err := newEventBody(subprotocol, event)
	if err != nil {
		return nil, nil, err
	}

	err = options.Unmarshal(payload, body)

	return event, body, err //nolint:wrapcheck // the caller names the event
}

// newEventBody gives event an empty body of the OCPP version, and returns it.
//
//nolint:ireturn // each version has its own message
func newEventBody(
	subprotocol string,
	event *pb.Event,
) (proto.Message, error) {
	switch subprotocol {
	case engine.OCPP16:
		body := new(events16.Event)
		event.Body = &pb.Event_Ocpp16{Ocpp16: body}

		return body, nil
	case engine.OCPP201:
		body := new(events201.Event)
		event.Body = &pb.Event_Ocpp201{Ocpp201: body}

		return body, nil
	case engine.OCPP21:
		body := new(events21.Event)
		event.Body = &pb.Event_Ocpp21{Ocpp21: body}

		return body, nil
	default:
		return nil, fmt.Errorf("%w: %q", errSubprotocol, subprotocol)
	}
}

// wrapEncodeEvent is the error format of an event without a stored form.
const wrapEncodeEvent = "postgres: encode event: %w"

// encodeEvent returns the stored form of an event whose body is body.
func encodeEvent(event *pb.Event, body proto.Message) ([]byte, error) {
	payload, err := proto.Marshal(&pb.Event{
		EventId:    "",
		StationId:  event.GetStationId(),
		ReceivedAt: event.GetReceivedAt(),
		Body:       nil,
	})
	if err != nil {
		return nil, fmt.Errorf(wrapEncodeEvent, err)
	}

	var options proto.MarshalOptions

	payload, err = options.MarshalAppend(payload, body)
	if err != nil {
		return nil, fmt.Errorf(wrapEncodeEvent, err)
	}

	return payload, nil
}

// storedEvent is a row of the table event before it has an id.
type storedEvent struct {
	identity    string
	subprotocol string
	// name is the name of the domain event.
	name    string
	payload []byte
	// content is the hash of the body: of the event without the time at
	// which the engine received it.
	content [sha256.Size]byte
}

// saveConnectionEvent saves the event of a connection that opened or closed,
// once: a second event with the same name for the same connection changes
// nothing, because the queue can deliver its message twice. An event of a
// station that was deleted is not saved (docs/adr/0033).
func saveConnectionEvent(
	ctx context.Context,
	rows scope,
	connectionID string,
	event storedEvent,
) error {
	err := rows.inTransaction(ctx, func(queries scopedQueries) error {
		// This can wait until the station is deleted, so it comes before the
		// lock that every station shares.
		err := holdStation(ctx, queries, event.identity)
		if err != nil {
			return err
		}

		err = lockEvents(ctx, queries)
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
	if errors.Is(err, registry.ErrUnknownStation) {
		return nil
	}

	return err
}

// messageKey is the key of the message in a context.
type messageKey struct{}

// WithMessage returns a context for the saves of one message of a station: the
// one with messageID on the connection. The engine applies a message again when
// it could not save the session after it. An event of the message that is in
// the log already is then not added again. One with another content is, such as
// a StartTransaction that gets a second transaction id, because the station can
// have the second answer.
//
// The log keeps a message ID that holds the character U+0000 in hexadecimal
// digits, because PostgreSQL text refuses the character.
func WithMessage(
	ctx context.Context,
	connectionID, messageID string,
) context.Context {
	source := connectionID + " " + messageID
	if strings.Contains(messageID, nul) {
		source = fmt.Sprintf("%s/%x", connectionID, messageID)
	}

	return context.WithValue(ctx, messageKey{}, source)
}

// addEvent adds an event to the outbox. With the message of [WithMessage], it
// adds an event with the same content only once.
func addEvent(
	ctx context.Context,
	queries scopedQueries,
	event storedEvent,
) error {
	message, known := ctx.Value(messageKey{}).(string)
	if !known {
		//nolint:wrapcheck // addEvents names the fault.
		return queries.AddEvent(ctx, gen.AddEventParams{
			OperatorID:  queries.operatorID,
			Identity:    event.identity,
			Subprotocol: event.subprotocol,
			Payload:     event.payload,
		})
	}

	//nolint:wrapcheck // addEvents names the fault.
	return queries.AddEventOnce(ctx, gen.AddEventOnceParams{
		OperatorID:  queries.operatorID,
		Identity:    event.identity,
		Subprotocol: event.subprotocol,
		Source:      event.source(message),
		Payload:     event.payload,
	})
}

// source names an event of the message of [WithMessage] in the log.
func (e storedEvent) source(message string) string {
	return fmt.Sprintf("%s %s %x", e.name, message, e.content)
}

// storedEvents returns the rows of the events of records. A store calls it
// before its transaction, so that it holds no lock meanwhile.
func storedEvents[R any](
	records []R,
	encode func(R) (storedEvent, error),
) ([]storedEvent, error) {
	rows := make([]storedEvent, len(records))

	for index, record := range records {
		row, err := encode(record)
		if err != nil {
			return nil, err
		}

		rows[index] = row
	}

	return rows, nil
}

// hasEvents reports whether the log has the events already, from the same
// message of [WithMessage]. The save of that message is then complete, because
// the events are saved with their change.
func hasEvents(
	ctx context.Context,
	queries scopedQueries,
	added []storedEvent,
) (bool, error) {
	message, known := ctx.Value(messageKey{}).(string)
	if !known {
		return false, nil
	}

	found := false

	for _, event := range added {
		var err error

		found, err = hasSource(ctx, queries, event.source(message))
		if err != nil || !found {
			return false, err
		}
	}

	return found, nil
}

func hasSource(
	ctx context.Context,
	queries scopedQueries,
	source string,
) (bool, error) {
	found, err := queries.HasEventSource(ctx, gen.HasEventSourceParams{
		OperatorID: queries.operatorID, Source: source,
	})
	if err != nil {
		return false, fmt.Errorf("postgres: find event: %w", err)
	}

	return found, nil
}

// addEvents adds the events to the outbox. It is the last step of its
// transaction, so that the other writers wait only for the commit.
func addEvents(
	ctx context.Context,
	queries scopedQueries,
	added []storedEvent,
) error {
	if len(added) == empty {
		return nil
	}

	err := lockEvents(ctx, queries)
	if err != nil {
		return err
	}

	for _, event := range added {
		err = addEvent(ctx, queries, event)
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

// newStoredEvent returns the row of an event with the name of its domain event.
func newStoredEvent(name string, event *pb.Event) (storedEvent, error) {
	var (
		subprotocol string
		body        proto.Message
	)

	switch own := event.GetBody().(type) {
	case *pb.Event_Ocpp16:
		subprotocol, body = engine.OCPP16, own.Ocpp16
	case *pb.Event_Ocpp201:
		subprotocol, body = engine.OCPP201, own.Ocpp201
	case *pb.Event_Ocpp21:
		subprotocol, body = engine.OCPP21, own.Ocpp21
	default:
		return storedEvent{}, errSubprotocol
	}

	payload, err := encodeEvent(event, body)
	if err != nil {
		return storedEvent{}, err
	}

	var options proto.MarshalOptions

	options.Deterministic = true

	content, err := options.Marshal(body)
	if err != nil {
		return storedEvent{}, fmt.Errorf(wrapEncodeEvent, err)
	}

	return storedEvent{
		identity:    event.GetStationId(),
		subprotocol: subprotocol,
		name:        name,
		payload:     payload,
		content:     sha256.Sum256(content),
	}, nil
}
