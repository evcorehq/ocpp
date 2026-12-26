-- name: GetOperator :one
SELECT operator_id, name, slug, decider_address
FROM operator
WHERE operator_id = sqlc.arg(operator_id);

-- name: GetOperatorBySlug :one
SELECT operator_id, name, slug, decider_address
FROM operator
WHERE slug = sqlc.arg(slug);

-- name: GetOperatorByToken :one
SELECT operator_id, name, slug, decider_address
FROM operator
WHERE token_hash = sqlc.arg(token_hash);

-- name: ListOperators :many
SELECT operator_id, name, slug, decider_address
FROM operator
WHERE slug > sqlc.arg(after)
ORDER BY slug
LIMIT sqlc.arg(max_operators);

-- name: AddOperator :execrows
INSERT INTO operator (operator_id, name, slug, decider_address, token_hash)
VALUES (
    sqlc.arg(operator_id),
    sqlc.arg(name),
    sqlc.arg(slug),
    sqlc.arg(decider_address),
    sqlc.arg(token_hash)
)
ON CONFLICT (slug) DO NOTHING;

-- name: SetOperatorName :one
UPDATE operator
SET name = sqlc.arg(name)
WHERE operator_id = sqlc.arg(operator_id)
RETURNING operator_id, name, slug, decider_address;

-- name: SetOperatorDecider :one
UPDATE operator
SET decider_address = sqlc.arg(decider_address)
WHERE operator_id = sqlc.arg(operator_id)
RETURNING operator_id, name, slug, decider_address;

-- name: SetOperatorToken :execrows
UPDATE operator
SET token_hash = sqlc.arg(token_hash)
WHERE operator_id = sqlc.arg(operator_id);

-- LockOperator waits for the stations that are being added: their foreign key
-- holds a lock on the row of the operator.
-- name: LockOperator :one
SELECT operator_id
FROM operator
WHERE operator_id = sqlc.arg(operator_id)
FOR UPDATE;

-- name: HasStation :one
SELECT EXISTS (
    SELECT 1
    FROM station
    WHERE operator_id = sqlc.arg(operator_id) AND deleted_at IS NULL
);

-- DeleteOperatorHistory deletes what the deleted stations of an operator left:
-- their history without personal data (docs/adr/0033).
-- name: DeleteOperatorHistory :exec
WITH deleted_stations AS (
    DELETE FROM station
    WHERE station.operator_id = sqlc.arg(operator_id)
),

deleted_transactions AS (
    DELETE FROM transaction
    WHERE transaction.operator_id = sqlc.arg(operator_id)
    RETURNING transaction.position
),

deleted_transaction_events AS (
    DELETE FROM transaction_event
    USING deleted_transactions
    WHERE transaction_event.transaction_position
        = deleted_transactions.position
),

deleted_station_connections AS (
    DELETE FROM station_connection
    WHERE station_connection.operator_id = sqlc.arg(operator_id)
),

deleted_station_sessions AS (
    DELETE FROM station_session
    WHERE station_session.operator_id = sqlc.arg(operator_id)
),

deleted_station_message_ids AS (
    DELETE FROM station_message_id
    WHERE station_message_id.operator_id = sqlc.arg(operator_id)
),

deleted_station_states AS (
    DELETE FROM station_state
    WHERE station_state.operator_id = sqlc.arg(operator_id)
),

deleted_connector_statuses AS (
    DELETE FROM connector_status
    WHERE connector_status.operator_id = sqlc.arg(operator_id)
),

deleted_connector_meter_values AS (
    DELETE FROM connector_meter_value
    WHERE connector_meter_value.operator_id = sqlc.arg(operator_id)
),

deleted_transaction_meter_values AS (
    DELETE FROM transaction_meter_value
    WHERE transaction_meter_value.operator_id = sqlc.arg(operator_id)
),

deleted_device_variables AS (
    DELETE FROM device_variable
    WHERE device_variable.operator_id = sqlc.arg(operator_id)
)

DELETE FROM event WHERE event.operator_id = sqlc.arg(operator_id);

-- name: DeleteOperator :execrows
DELETE FROM operator WHERE operator_id = sqlc.arg(operator_id);
