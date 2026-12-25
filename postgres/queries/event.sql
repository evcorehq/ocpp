-- LockEvents makes the writers of events wait for each other until the end
-- of the transaction.
-- name: LockEvents :exec
SELECT pg_advisory_xact_lock(sqlc.arg(lock_key)::bigint);

-- name: AddEvent :exec
INSERT INTO event (identity_key, subprotocol, payload)
VALUES (
    lower(sqlc.arg(identity)::text), sqlc.arg(subprotocol), sqlc.arg(payload)
);

-- name: AddEventOnce :exec
INSERT INTO event (identity_key, subprotocol, source, payload)
VALUES (
    lower(sqlc.arg(identity)::text),
    sqlc.arg(subprotocol),
    sqlc.arg(source)::text,
    sqlc.arg(payload)
)
ON CONFLICT (source) DO NOTHING;

-- name: ListEventsAfter :many
SELECT event_id, payload
FROM event
WHERE event_id > sqlc.arg(event_id) AND subprotocol = sqlc.arg(subprotocol)
ORDER BY event_id
LIMIT sqlc.arg(max_events);

-- name: HasEvent :one
SELECT EXISTS (
    SELECT 1
    FROM event
    WHERE event_id = sqlc.arg(event_id)
        AND subprotocol = sqlc.arg(subprotocol)
);
