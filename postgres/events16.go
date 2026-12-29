package postgres

import (
	"context"
	"fmt"

	"github.com/evcorehq/ocpp/grpc16/events"
	domain "github.com/evcorehq/ocpp16/events"
)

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

	return newStoredEvent(record.Event.EventName(), event)
}
