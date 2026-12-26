-- name: GetSession :one
SELECT
    identity, connection_id, subprotocol, connected_at, call_timeout_ms,
    to_station, from_station, outbox
FROM station_session
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = lower(sqlc.arg(identity)::text);

-- name: PutSession :exec
INSERT INTO station_session (
    operator_id, identity_key, identity, connection_id, subprotocol,
    connected_at, call_timeout_ms, to_station, from_station, outbox
)
VALUES (
    sqlc.arg(operator_id),
    lower(sqlc.arg(identity)::text),
    sqlc.arg(identity),
    sqlc.arg(connection_id),
    sqlc.arg(subprotocol),
    sqlc.arg(connected_at),
    sqlc.arg(call_timeout_ms),
    sqlc.arg(to_station),
    sqlc.arg(from_station),
    sqlc.arg(outbox)
)
ON CONFLICT (operator_id, identity_key) DO UPDATE
SET identity = excluded.identity,
    connection_id = excluded.connection_id,
    subprotocol = excluded.subprotocol,
    connected_at = excluded.connected_at,
    call_timeout_ms = excluded.call_timeout_ms,
    to_station = excluded.to_station,
    from_station = excluded.from_station,
    outbox = excluded.outbox;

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
