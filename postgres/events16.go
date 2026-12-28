//nolint:dupl // each OCPP version has its own Go types.
package postgres

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/evcorehq/ocpp/grpc16/events"
	domain "github.com/evcorehq/ocpp16/events"
	pb "github.com/evcorehq/ocppapi/ocpp16/events"
	"github.com/evcorehq/ocppcore/engine"
)

// EventLog16 is the [github.com/evcorehq/ocpp/grpc16/events.Log] of the OCPP
// 1.6 Events API on the table event, which [Store16] writes. Build it with
// [NewEventLog16]. It is safe for concurrent use.
//
// The engine keeps every event for ever. The events of a deleted station stay
// too, without its personal data (docs/adr/0033).
type EventLog16 struct {
	log *eventLog[*pb.Event]
}

var _ events.Log = (*EventLog16)(nil)

// NewEventLog16 returns the event log of OCPP 1.6 on database
// for the operator with the id.
func NewEventLog16(database *sql.DB, operatorID string) *EventLog16 {
	return &EventLog16{log: &eventLog[*pb.Event]{
		scope:        scope{database: database, operatorID: operatorID},
		subprotocol:  engine.OCPP16,
		errInvalidId: events.ErrInvalidEventId,
		newEvent: func(eventId string) *pb.Event {
			event := new(pb.Event)
			event.EventId = eventId

			return event
		},
	}}
}

// After implements [github.com/evcorehq/ocpp/grpc16/events.Log].
func (l *EventLog16) After(
	ctx context.Context,
	eventId string,
	limit int,
) ([]*pb.Event, error) {
	return l.log.After(ctx, eventId, limit)
}

// SaveConnectionEvent saves the event of a connection that opened or closed,
// once: a second event with the same name for the same connection changes
// nothing, because the queue can deliver its message twice.
func (s *Store16) SaveConnectionEvent(
	ctx context.Context,
	connectionID string,
	record domain.Record,
) error {
	event, err := encodeEvent16(record)
	if err != nil {
		return err
	}

	return saveConnectionEvent(ctx, s.scope, connectionID, event)
}

// encodeEvent16 returns the row of an event.
func encodeEvent16(record domain.Record) (storedEvent, error) {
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
		subprotocol: engine.OCPP16,
		name:        record.Event.EventName(),
		payload:     payload,
	}, nil
}
