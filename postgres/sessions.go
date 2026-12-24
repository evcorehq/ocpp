package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/evcorehq/ocpp/postgres/gen"
	"github.com/evcorehq/ocppcore"
)

// Sessions is the [ocppcore.SessionStore] on the tables station_session and
// station_message_id. Build it with [NewSessions]. It is safe for concurrent
// use.
//
// PostgreSQL keeps ConnectedAt to the microsecond, and Sessions keeps
// Timeout to the millisecond.
type Sessions struct {
	database *sql.DB
}

var _ ocppcore.SessionStore = (*Sessions)(nil)

// The codes of the column station_message_id.sender.
const (
	codeUnknown int16 = iota
	codeCSMS
	codeStation
)

// pendingCall is the stored form of an [ocppcore.PendingCall].
type pendingCall struct {
	MessageId string    `json:"messageId"`
	Action    string    `json:"action"`
	SentAt    time.Time `json:"sentAt"`
	Deadline  time.Time `json:"deadline"`
}

// outgoing is the stored form of an [ocppcore.Outgoing].
type outgoing struct {
	Call      bool   `json:"call"`
	MessageId string `json:"messageId"`
	Action    string `json:"action"`
	Frame     string `json:"frame"`
}

// NewSessions returns the OCPP-J session store on database.
func NewSessions(database *sql.DB) *Sessions {
	return &Sessions{database: database}
}

// Load implements [ocppcore.SessionStore].
func (s *Sessions) Load(
	ctx context.Context,
	identity string,
) (ocppcore.Session, error) {
	row, err := gen.New(s.database).GetSession(ctx, identity)
	if errors.Is(err, sql.ErrNoRows) {
		return ocppcore.Session{}, fmt.Errorf(
			"postgres: %q: %w", identity, ocppcore.ErrNoSession,
		)
	}

	if err != nil {
		return ocppcore.Session{}, fmt.Errorf("postgres: get session: %w", err)
	}

	return fromSessionRow(row)
}

// Seen implements [ocppcore.SessionStore].
func (s *Sessions) Seen(
	ctx context.Context,
	key ocppcore.MessageKey,
) (bool, error) {
	seen, err := gen.New(s.database).HasMessageId(ctx, gen.HasMessageIdParams{
		Identity:     key.Identity,
		ConnectionID: key.ConnectionId,
		Sender:       senderCode(key.Sender),
		MessageID:    []byte(key.MessageId),
	})
	if err != nil {
		return false, fmt.Errorf("postgres: find message ID: %w", err)
	}

	return seen, nil
}

// Save implements [ocppcore.SessionStore].
func (s *Sessions) Save(
	ctx context.Context,
	session ocppcore.Session,
	taken ...ocppcore.MessageKey,
) error {
	params, err := toSessionParams(session)
	if err != nil {
		return err
	}

	return s.inTransaction(ctx, func(queries *gen.Queries) error {
		err := takeMessageIDs(ctx, queries, taken)
		if err != nil {
			return err
		}

		err = queries.PutSession(ctx, params)
		if err != nil {
			return fmt.Errorf("postgres: put session: %w", err)
		}

		return nil
	})
}

// Delete implements [ocppcore.SessionStore].
func (s *Sessions) Delete(
	ctx context.Context,
	identity, connectionId string,
) error {
	var deleted int64

	err := s.inTransaction(ctx, func(queries *gen.Queries) error {
		err := queries.DeleteMessageIds(ctx, gen.DeleteMessageIdsParams{
			Identity:     identity,
			ConnectionID: connectionId,
		})
		if err != nil {
			return fmt.Errorf("postgres: delete message IDs: %w", err)
		}

		deleted, err = queries.DeleteSession(ctx, gen.DeleteSessionParams{
			Identity:     identity,
			ConnectionID: connectionId,
		})
		if err != nil {
			return fmt.Errorf("postgres: delete session: %w", err)
		}

		return nil
	})
	if err != nil {
		return err
	}

	// The message IDs are gone also when no session matched, so this comes
	// after the commit.
	if deleted == noRows {
		return fmt.Errorf("postgres: %q: %w", identity, ocppcore.ErrNoSession)
	}

	return nil
}

// inTransaction runs work in one transaction, and commits it when work
// returns nil.
func (s *Sessions) inTransaction(
	ctx context.Context,
	work func(*gen.Queries) error,
) error {
	transaction, err := s.database.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("postgres: begin: %w", err)
	}

	defer transaction.Rollback() //nolint:errcheck // no-op after Commit

	err = work(gen.New(transaction))
	if err != nil {
		return err
	}

	err = transaction.Commit()
	if err != nil {
		return fmt.Errorf("postgres: commit: %w", err)
	}

	return nil
}

// takeMessageIDs records every key, or returns
// [ocppcore.ErrDuplicateMessageId] when one was recorded before.
func takeMessageIDs(
	ctx context.Context,
	queries *gen.Queries,
	keys []ocppcore.MessageKey,
) error {
	for _, key := range keys {
		err := takeMessageID(ctx, queries, key)
		if err != nil {
			return err
		}
	}

	return nil
}

func takeMessageID(
	ctx context.Context,
	queries *gen.Queries,
	key ocppcore.MessageKey,
) error {
	added, err := queries.AddMessageId(ctx, gen.AddMessageIdParams{
		Identity:     key.Identity,
		ConnectionID: key.ConnectionId,
		Sender:       senderCode(key.Sender),
		MessageID:    []byte(key.MessageId),
	})
	if err != nil {
		return fmt.Errorf("postgres: add message ID: %w", err)
	}

	if added == noRows {
		return fmt.Errorf("postgres: %w", ocppcore.ErrDuplicateMessageId)
	}

	return nil
}

// senderCode returns the value of the column station_message_id.sender. The
// table refuses the code of a direction that ocppcore does not name.
func senderCode(sender ocppcore.Direction) int16 {
	switch sender {
	case ocppcore.CSMSToStation:
		return codeCSMS
	case ocppcore.StationToCSMS:
		return codeStation
	default:
		return codeUnknown
	}
}

// toSessionParams returns the row of session.
func toSessionParams(session ocppcore.Session) (gen.PutSessionParams, error) {
	var inFlight *pendingCall

	if !session.ToStation.IsZero() {
		call := pendingCall(session.ToStation)
		inFlight = &call
	}

	received := make([]pendingCall, len(session.FromStation))
	for index, call := range session.FromStation {
		received[index] = pendingCall(call)
	}

	waiting := make([]outgoing, len(session.Outbox))
	for index, frame := range session.Outbox {
		waiting[index] = outgoing(frame)
	}

	toStation, toErr := json.Marshal(inFlight)
	fromStation, fromErr := json.Marshal(received)
	outbox, outboxErr := json.Marshal(waiting)

	err := errors.Join(toErr, fromErr, outboxErr)
	if err != nil {
		return gen.PutSessionParams{}, fmt.Errorf(
			"postgres: encode session: %w", err,
		)
	}

	return gen.PutSessionParams{
		Identity:      session.Identity,
		ConnectionID:  session.ConnectionId,
		Subprotocol:   session.Subprotocol,
		ConnectedAt:   session.ConnectedAt,
		CallTimeoutMs: session.Timeout.Milliseconds(),
		ToStation:     toStation,
		FromStation:   fromStation,
		Outbox:        outbox,
	}, nil
}

// fromSessionRow returns the session of row.
func fromSessionRow(row gen.GetSessionRow) (ocppcore.Session, error) {
	var (
		inFlight pendingCall
		received []pendingCall
		waiting  []outgoing
	)

	// JSON null leaves inFlight at its zero value: no CALL in flight.
	err := errors.Join(
		json.Unmarshal(row.ToStation, &inFlight),
		json.Unmarshal(row.FromStation, &received),
		json.Unmarshal(row.Outbox, &waiting),
	)
	if err != nil {
		return ocppcore.Session{}, fmt.Errorf(
			"postgres: decode session: %w", err,
		)
	}

	session := ocppcore.Session{
		Identity:     row.Identity,
		ConnectionId: row.ConnectionID,
		Subprotocol:  row.Subprotocol,
		ConnectedAt:  row.ConnectedAt,
		Timeout:      time.Duration(row.CallTimeoutMs) * time.Millisecond,
		ToStation:    ocppcore.PendingCall(inFlight),
		FromStation:  nil,
		Outbox:       nil,
	}

	for _, call := range received {
		session.FromStation = append(
			session.FromStation, ocppcore.PendingCall(call),
		)
	}

	for _, frame := range waiting {
		session.Outbox = append(session.Outbox, ocppcore.Outgoing(frame))
	}

	return session, nil
}
