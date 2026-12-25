-- name: NextTransactionId :one
SELECT nextval('transaction_id_seq')::integer;

-- name: GetTransaction :one
SELECT identity, start_request, start_response, stop_request
FROM transaction
WHERE identity_key = lower(sqlc.arg(identity)::text)
    AND subprotocol = sqlc.arg(subprotocol)
    AND transaction_id = sqlc.arg(transaction_id);

-- The highest transactionId comes first. The ids of OCPP 1.6 are positive
-- integers, so the longer text is the higher id; a cast would fail on the
-- text ids of the other versions. An empty before sets no bound.
-- name: ListTransactions :many
SELECT identity, start_request, start_response, stop_request
FROM transaction
WHERE identity_key = lower(sqlc.arg(identity)::text)
    AND subprotocol = sqlc.arg(subprotocol)
    AND (
        sqlc.arg(before)::text = ''
        OR (length(transaction_id), transaction_id COLLATE "C")
            < (length(sqlc.arg(before)::text), sqlc.arg(before)::text)
    )
ORDER BY length(transaction_id) DESC, transaction_id COLLATE "C" DESC
LIMIT sqlc.arg(max_count);

-- A transaction starts once, so only the stop can change.
-- name: PutTransaction :exec
INSERT INTO transaction (
    identity_key, identity, subprotocol, transaction_id,
    start_request, start_response, stop_request
)
VALUES (
    lower(sqlc.arg(identity)::text),
    sqlc.arg(identity),
    sqlc.arg(subprotocol),
    sqlc.arg(transaction_id),
    sqlc.arg(start_request),
    sqlc.arg(start_response),
    sqlc.arg(stop_request)
)
ON CONFLICT (identity_key, subprotocol, transaction_id) DO UPDATE
SET stop_request = excluded.stop_request;

-- name: ListTransactionMeterValues :many
SELECT request
FROM transaction_meter_value
WHERE identity_key = lower(sqlc.arg(identity)::text)
    AND subprotocol = sqlc.arg(subprotocol)
    AND transaction_id = sqlc.arg(transaction_id)
ORDER BY position;

-- name: CountTransactionMeterValues :one
SELECT count(*)
FROM transaction_meter_value
WHERE identity_key = lower(sqlc.arg(identity)::text)
    AND subprotocol = sqlc.arg(subprotocol)
    AND transaction_id = sqlc.arg(transaction_id);

-- name: AddTransactionMeterValue :exec
INSERT INTO transaction_meter_value (
    identity_key, subprotocol, transaction_id, position, request
)
VALUES (
    lower(sqlc.arg(identity)::text),
    sqlc.arg(subprotocol),
    sqlc.arg(transaction_id),
    sqlc.arg(position),
    sqlc.arg(request)
);
