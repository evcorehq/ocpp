package postgres

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/evcorehq/ocpp/grpc21/events"
	domain "github.com/evcorehq/ocpp21/events"
	pb "github.com/evcorehq/ocppapi/ocpp21/events"
	"github.com/evcorehq/ocppcore/engine"
)

// EventLog21 is the [github.com/evcorehq/ocpp/grpc21/events.Log] of the OCPP
// 2.1 Events API on the table event, which [Store21] writes. Build it with
// [NewEventLog21]. It is safe for concurrent use.
//
// The engine keeps every event for ever. The events of a deleted station stay
// too, without its personal data (docs/adr/0033).
type EventLog21 struct {
	log *eventLog[*pb.Event]
}

var _ events.Log = (*EventLog21)(nil)

// NewEventLog21 returns the event log of OCPP 2.1 on database
// for the operator with the id.
func NewEventLog21(database *sql.DB, operatorID string) *EventLog21 {
	return &EventLog21{log: &eventLog[*pb.Event]{
		scope:        scope{database: database, operatorID: operatorID},
		subprotocol:  engine.OCPP21,
		errInvalidId: events.ErrInvalidEventId,
		newEvent: func(eventId string) *pb.Event {
			event := new(pb.Event)
			event.EventId = eventId

			return event
		},
	}}
}

// After implements [github.com/evcorehq/ocpp/grpc21/events.Log].
func (l *EventLog21) After(
	ctx context.Context,
	eventId string,
	limit int,
) ([]*pb.Event, error) {
	return l.log.After(ctx, eventId, limit)
}

// SaveConnectionEvent saves the event of a connection that opened or closed,
// once: a second event with the same name for the same connection changes
// nothing, because the queue can deliver its message twice.
func (s *Store21) SaveConnectionEvent(
	ctx context.Context,
	connectionID string,
	record domain.Record,
) error {
	event, err := encodeEvent21(record)
	if err != nil {
		return err
	}

	return saveConnectionEvent(ctx, s.scope, connectionID, event)
}

// encodeEvent21 returns the row of an event.
func encodeEvent21(record domain.Record) (storedEvent, error) {
	event, err := events.NewEvent(record)
	if err != nil {
		return storedEvent{}, fmt.Errorf("postgres: %w", err)
	}

	payload, err := encodeEvent(event)
	if err != nil {
		return storedEvent{}, err
	}

	return storedEvent{
		identity:    event.GetStationId(),
		subprotocol: engine.OCPP21,
		name:        record.Event.EventName(),
		payload:     payload,
	}, nil
}
