-- name: NextTransactionId :one
SELECT nextval('transaction_id_seq')::integer;

-- name: GetTransaction :one
SELECT
    position, identity, transaction_id, start_request, start_response,
    stop_request
FROM transaction
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = lower(sqlc.arg(identity)::text)
    AND subprotocol = sqlc.arg(subprotocol)
    AND lower(transaction_id) = lower(sqlc.arg(transaction_id)::text);

-- The highest transactionId comes first. The ids of OCPP 1.6 are positive
-- integers, so the longer text is the higher id; a cast would fail on the
-- text ids of the other versions. An empty before sets no bound.
-- name: ListTransactions :many
SELECT
    position, identity, transaction_id, start_request, start_response,
    stop_request
FROM transaction
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = lower(sqlc.arg(identity)::text)
    AND subprotocol = sqlc.arg(subprotocol)
    AND (
        sqlc.arg(before)::text = ''
        OR (length(transaction_id), transaction_id COLLATE "C")
            < (length(sqlc.arg(before)::text), sqlc.arg(before)::text)
    )
ORDER BY length(transaction_id) DESC, transaction_id COLLATE "C" DESC
LIMIT sqlc.arg(max_count);

-- A transaction starts once, so only the stop can change. A JSON null leaves the
-- stop that is stored: a late save of a core that lost the station does not open
-- the transaction again.
-- name: PutTransaction :exec
INSERT INTO transaction AS kept (
    operator_id, identity_key, identity, subprotocol, transaction_id,
    start_request, start_response, stop_request
)
VALUES (
    sqlc.arg(operator_id),
    lower(sqlc.arg(identity)::text),
    sqlc.arg(identity),
    sqlc.arg(subprotocol),
    sqlc.arg(transaction_id),
    sqlc.arg(start_request),
    sqlc.arg(start_response),
    sqlc.arg(stop_request)
)
ON CONFLICT (
    operator_id, identity_key, subprotocol, lower(transaction_id)
) DO UPDATE
SET stop_request = CASE excluded.stop_request::text
        WHEN 'null' THEN kept.stop_request
        ELSE excluded.stop_request
    END;

-- name: ListTransactionMeterValues :many
SELECT request
FROM transaction_meter_value
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = lower(sqlc.arg(identity)::text)
    AND subprotocol = sqlc.arg(subprotocol)
    AND transaction_id = sqlc.arg(transaction_id)
ORDER BY position;

-- name: CountTransactionMeterValues :one
SELECT count(*)
FROM transaction_meter_value
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = lower(sqlc.arg(identity)::text)
    AND subprotocol = sqlc.arg(subprotocol)
    AND transaction_id = sqlc.arg(transaction_id);

-- name: AddTransactionMeterValue :exec
INSERT INTO transaction_meter_value (
    operator_id, identity_key, subprotocol, transaction_id, position, request
)
VALUES (
    sqlc.arg(operator_id),
    lower(sqlc.arg(identity)::text),
    sqlc.arg(subprotocol),
    sqlc.arg(transaction_id),
    sqlc.arg(position),
    sqlc.arg(request)
);

-- The transaction that the CSMS heard of last comes first. A before of 0 sets
-- no bound.
-- name: ListNewestTransactions :many
SELECT
    position, identity, transaction_id, start_request, stop_request
FROM transaction
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = lower(sqlc.arg(identity)::text)
    AND subprotocol = sqlc.arg(subprotocol)
    AND (
        sqlc.arg(before)::bigint = 0
        OR position < sqlc.arg(before)::bigint
    )
ORDER BY position DESC
LIMIT sqlc.arg(max_count);

-- PutTransactionEvents creates the transaction or adds to it: a JSON null
-- leaves the request that is stored. The first transactionId stays.
-- name: PutTransactionEvents :one
INSERT INTO transaction AS kept (
    operator_id, identity_key, identity, subprotocol, transaction_id,
    start_request, start_response, stop_request
)
VALUES (
    sqlc.arg(operator_id),
    lower(sqlc.arg(identity)::text),
    sqlc.arg(identity),
    sqlc.arg(subprotocol),
    sqlc.arg(transaction_id),
    sqlc.arg(start_request),
    'null',
    sqlc.arg(stop_request)
)
ON CONFLICT (
    operator_id, identity_key, subprotocol, lower(transaction_id)
) DO UPDATE
SET start_request = CASE excluded.start_request::text
        WHEN 'null' THEN kept.start_request
        ELSE excluded.start_request
    END,
    stop_request = CASE excluded.stop_request::text
        WHEN 'null' THEN kept.stop_request
        ELSE excluded.stop_request
    END
RETURNING position;

-- A repeated event replaces the one with the same seqNo.
-- name: PutUpdatedEvent :exec
INSERT INTO transaction_event (transaction_position, seq_no, request)
VALUES (
    sqlc.arg(transaction_position), sqlc.arg(seq_no), sqlc.arg(request)
)
ON CONFLICT (transaction_position, seq_no) DO UPDATE
SET request = excluded.request;

-- name: ListUpdatedEvents :many
SELECT request
FROM transaction_event
WHERE transaction_position = sqlc.arg(transaction_position)
ORDER BY seq_no;
