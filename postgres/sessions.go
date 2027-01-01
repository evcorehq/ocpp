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
	scope
}

var _ ocppcore.SessionStore = (*Sessions)(nil)

// The codes of the column station_message_id.sender.
const (
	codeUnknown int16 = iota
	codeCSMS
	codeStation
)

// notSaved is the revision of a session that the table does not have.
const notSaved = 0

// pendingCall is the stored form of an [ocppcore.PendingCall].
type pendingCall struct {
	MessageId string    `json:"messageId"`
	Action    string    `json:"action"`
	Caller    string    `json:"caller"`
	SentAt    time.Time `json:"sentAt"`
	Deadline  time.Time `json:"deadline"`
}

// outgoing is the stored form of an [ocppcore.Outgoing].
type outgoing struct {
	Call      bool   `json:"call"`
	MessageId string `json:"messageId"`
	Action    string `json:"action"`
	Frame     string `json:"frame"`
	Caller    string `json:"caller"`
	// Deadline is missing in the rows of an older version.
	Deadline time.Time `json:"deadline,omitzero"`
}

// NewSessions returns the OCPP-J session store on database
// for the operator with the id.
func NewSessions(database *sql.DB, operatorID string) *Sessions {
	return &Sessions{scope{database: database, operatorID: operatorID}}
}

// Load implements [ocppcore.SessionStore].
func (s *Sessions) Load(
	ctx context.Context,
	identity string,
) (ocppcore.Session, error) {
	row, err := s.queries().GetSession(ctx, gen.GetSessionParams{
		OperatorID: s.operatorID,
		Identity:   identity,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return ocppcore.Session{}, fmt.Errorf(
			wrapStation, identity, ocppcore.ErrNoSession,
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
	seen, err := s.queries().HasMessageId(ctx, gen.HasMessageIdParams{
		OperatorID:   s.operatorID,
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
) (ocppcore.Session, error) {
	params, err := toSessionParams(s.operatorID, session)
	if err != nil {
		return session, err
	}

	var revision int64

	err = s.inTransaction(ctx, func(queries scopedQueries) error {
		err := takeMessageIDs(ctx, queries, taken)
		if err != nil {
			return err
		}

		revision, err = putSession(ctx, queries, params)

		return err
	})
	if err != nil {
		return session, err
	}

	session.Revision = revision

	return session, nil
}

// Delete implements [ocppcore.SessionStore].
func (s *Sessions) Delete(
	ctx context.Context,
	identity, connectionId string,
) error {
	var deleted int64

	err := s.inTransaction(ctx, func(queries scopedQueries) error {
		var err error

		// The session comes first, so that a save in progress ends before the
		// next statement looks for its message ID.
		deleted, err = queries.DeleteSession(ctx, gen.DeleteSessionParams{
			OperatorID:   queries.operatorID,
			Identity:     identity,
			ConnectionID: connectionId,
		})
		if err != nil {
			return fmt.Errorf("postgres: delete session: %w", err)
		}

		err = queries.DeleteMessageIds(ctx, gen.DeleteMessageIdsParams{
			OperatorID:   queries.operatorID,
			Identity:     identity,
			ConnectionID: connectionId,
		})
		if err != nil {
			return fmt.Errorf("postgres: delete message IDs: %w", err)
		}

		return nil
	})
	if err != nil {
		return err
	}

	// The message IDs are gone also when no session matched, so this comes
	// after the commit.
	if deleted == noRows {
		return fmt.Errorf(wrapStation, identity, ocppcore.ErrNoSession)
	}

	return nil
}

// putSession stores the session of params in place of the one with the same
// revision, and returns the new revision. It returns [ocppcore.ErrConflict]
// when the stored one has another.
func putSession(
	ctx context.Context,
	queries scopedQueries,
	params gen.ReplaceSessionParams,
) (int64, error) {
	put := func() (int64, error) {
		return queries.ReplaceSession(ctx, params)
	}
	if params.Revision == notSaved {
		put = func() (int64, error) {
			return queries.AddSession(ctx, toNewSession(params))
		}
	}

	revision, err := put()
	if errors.Is(err, sql.ErrNoRows) {
		return notSaved, fmt.Errorf(
			wrapStation, params.Identity, ocppcore.ErrConflict,
		)
	}

	if err != nil {
		return notSaved, fmt.Errorf("postgres: put session: %w", err)
	}

	return revision, nil
}

// toNewSession returns the session of params as one that the table does not
// have.
func toNewSession(params gen.ReplaceSessionParams) gen.AddSessionParams {
	return gen.AddSessionParams{
		Identity:      params.Identity,
		ConnectionID:  params.ConnectionID,
		Subprotocol:   params.Subprotocol,
		ConnectedAt:   params.ConnectedAt,
		CallTimeoutMs: params.CallTimeoutMs,
		ToStation:     params.ToStation,
		FromStation:   params.FromStation,
		Outbox:        params.Outbox,
		Sent:          params.Sent,
		OperatorID:    params.OperatorID,
	}
}

// takeMessageIDs records every key, or returns
// [ocppcore.ErrDuplicateMessageId] when one was recorded before.
func takeMessageIDs(
	ctx context.Context,
	queries scopedQueries,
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
	queries scopedQueries,
	key ocppcore.MessageKey,
) error {
	added, err := queries.AddMessageId(ctx, gen.AddMessageIdParams{
		OperatorID:   queries.operatorID,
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
func toSessionParams(
	operatorID string,
	session ocppcore.Session,
) (gen.ReplaceSessionParams, error) {
	var inFlight *pendingCall

	if !session.ToStation.IsZero() {
		call := pendingCall(session.ToStation)
		inFlight = &call
	}

	received := make([]pendingCall, len(session.FromStation))
	for index, call := range session.FromStation {
		received[index] = pendingCall(call)
	}

	toStation, toErr := json.Marshal(inFlight)
	fromStation, fromErr := json.Marshal(received)
	outbox, outboxErr := json.Marshal(storedFrames(session.Outbox))
	sent, sentErr := json.Marshal(storedFrames(session.Sent))

	err := errors.Join(toErr, fromErr, outboxErr, sentErr)
	if err != nil {
		return gen.ReplaceSessionParams{}, fmt.Errorf(
			"postgres: encode session: %w", err,
		)
	}

	return gen.ReplaceSessionParams{
		OperatorID:    operatorID,
		Identity:      session.Identity,
		ConnectionID:  session.ConnectionId,
		Subprotocol:   session.Subprotocol,
		ConnectedAt:   session.ConnectedAt,
		CallTimeoutMs: session.Timeout.Milliseconds(),
		ToStation:     toStation,
		FromStation:   fromStation,
		Outbox:        outbox,
		Sent:          sent,
		Revision:      session.Revision,
	}, nil
}

// storedFrames returns the stored form of frames.
func storedFrames(frames []ocppcore.Outgoing) []outgoing {
	stored := make([]outgoing, len(frames))
	for index, frame := range frames {
		stored[index] = outgoing(frame)
	}

	return stored
}

// framesOf returns the frames of their stored form.
func framesOf(stored []outgoing) []ocppcore.Outgoing {
	if len(stored) == empty {
		return nil
	}

	frames := make([]ocppcore.Outgoing, len(stored))
	for index, frame := range stored {
		frames[index] = ocppcore.Outgoing(frame)
	}

	return frames
}

// fromSessionRow returns the session of row.
func fromSessionRow(row gen.GetSessionRow) (ocppcore.Session, error) {
	var (
		inFlight pendingCall
		received []pendingCall
		waiting  []outgoing
		sent     []outgoing
	)

	// JSON null leaves inFlight at its zero value: no CALL in flight.
	err := errors.Join(
		json.Unmarshal(row.ToStation, &inFlight),
		json.Unmarshal(row.FromStation, &received),
		json.Unmarshal(row.Outbox, &waiting),
		json.Unmarshal(row.Sent, &sent),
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
		Outbox:       framesOf(waiting),
		Sent:         framesOf(sent),
		Revision:     row.Revision,
	}

	for _, call := range received {
		session.FromStation = append(
			session.FromStation, ocppcore.PendingCall(call),
		)
	}

	return session, nil
}
