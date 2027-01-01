-- name: GetSession :one
SELECT
    identity, connection_id, subprotocol, connected_at, call_timeout_ms,
    to_station, from_station, outbox, sent, revision
FROM station_session
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = lower(sqlc.arg(identity)::text);

-- name: AddSession :one
INSERT INTO station_session (
    identity_key, identity, connection_id, subprotocol, connected_at,
    call_timeout_ms, to_station, from_station, outbox, sent, operator_id,
    revision
)
VALUES (
    lower(sqlc.arg(identity)::text),
    sqlc.arg(identity),
    sqlc.arg(connection_id),
    sqlc.arg(subprotocol),
    sqlc.arg(connected_at),
    sqlc.arg(call_timeout_ms),
    sqlc.arg(to_station),
    sqlc.arg(from_station),
    sqlc.arg(outbox),
    sqlc.arg(sent),
    sqlc.arg(operator_id),
    nextval('station_session_revision_seq')
)
ON CONFLICT (operator_id, identity_key) DO NOTHING
RETURNING revision;

-- name: ReplaceSession :one
UPDATE station_session
SET identity = sqlc.arg(identity),
    connection_id = sqlc.arg(connection_id),
    subprotocol = sqlc.arg(subprotocol),
    connected_at = sqlc.arg(connected_at),
    call_timeout_ms = sqlc.arg(call_timeout_ms),
    to_station = sqlc.arg(to_station),
    from_station = sqlc.arg(from_station),
    outbox = sqlc.arg(outbox),
    sent = sqlc.arg(sent),
    revision = nextval('station_session_revision_seq')
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = lower(sqlc.arg(identity)::text)
    AND revision = sqlc.arg(revision)
RETURNING revision;

-- HoldSession returns the revision of the session, and keeps every other
-- transaction from changing the session until this one ends.
-- name: HoldSession :one
SELECT revision
FROM station_session
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = lower(sqlc.arg(identity)::text)
FOR SHARE;

-- LockSession waits until no transaction holds or changes the session, and
-- keeps them all waiting until this one ends.
-- name: LockSession :exec
SELECT revision
FROM station_session
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = lower(sqlc.arg(identity)::text)
FOR UPDATE;

-- name: DeleteSession :execrows
DELETE FROM station_session
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = lower(sqlc.arg(identity)::text)
    AND connection_id = sqlc.arg(connection_id);

-- name: HasMessageId :one
SELECT EXISTS (
    SELECT 1
    FROM station_message_id
    WHERE operator_id = sqlc.arg(operator_id)
        AND identity_key = lower(sqlc.arg(identity)::text)
        AND connection_id = sqlc.arg(connection_id)
        AND sender = sqlc.arg(sender)
        AND message_id = sqlc.arg(message_id)
);

-- name: AddMessageId :execrows
INSERT INTO station_message_id (
    operator_id, identity_key, connection_id, sender, message_id
)
VALUES (
    sqlc.arg(operator_id),
    lower(sqlc.arg(identity)::text),
    sqlc.arg(connection_id),
    sqlc.arg(sender),
    sqlc.arg(message_id)
)
ON CONFLICT DO NOTHING;

-- name: DeleteMessageIds :exec
DELETE FROM station_message_id
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = lower(sqlc.arg(identity)::text)
    AND connection_id = sqlc.arg(connection_id);
