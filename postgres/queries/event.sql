-- LockEvents makes the writers of events wait for each other until the end
-- of the transaction.
-- name: LockEvents :exec
SELECT pg_advisory_xact_lock(sqlc.arg(lock_key)::bigint);

-- name: AddEvent :exec
INSERT INTO event (operator_id, identity_key, subprotocol, payload)
VALUES (
    sqlc.arg(operator_id),
    lower(sqlc.arg(identity)::text),
    sqlc.arg(subprotocol),
    sqlc.arg(payload)
);

-- name: AddEventOnce :exec
INSERT INTO event (operator_id, identity_key, subprotocol, source, payload)
VALUES (
    sqlc.arg(operator_id),
    lower(sqlc.arg(identity)::text),
    sqlc.arg(subprotocol),
    sqlc.arg(source)::text,
    sqlc.arg(payload)
)
ON CONFLICT (operator_id, source) DO NOTHING;

-- name: HasEventSource :one
SELECT EXISTS (
    SELECT 1
    FROM event
    WHERE operator_id = sqlc.arg(operator_id)
        AND source = sqlc.arg(source)::text
);

-- name: ListEventsAfter :many
SELECT event_id, subprotocol, payload
FROM event
WHERE operator_id = sqlc.arg(operator_id)
    AND event_id > sqlc.arg(event_id)
ORDER BY event_id
LIMIT sqlc.arg(max_events);

-- name: HasEvent :one
SELECT EXISTS (
    SELECT 1
    FROM event
    WHERE operator_id = sqlc.arg(operator_id)
        AND event_id = sqlc.arg(event_id)
);
