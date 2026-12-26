-- The queries that take the personal data out of the history of a deleted
-- station. identity_key is its pseudonym.

-- name: ListBootRequests :many
SELECT boot_request
FROM station_state
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = sqlc.arg(identity_key);

-- name: SetBootRequest :exec
UPDATE station_state
SET boot_request = sqlc.arg(request)
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = sqlc.arg(identity_key);

-- name: ListStatusRequests :many
SELECT subprotocol, evse_id, connector_id, request
FROM connector_status
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = sqlc.arg(identity_key);

-- name: SetStatusRequest :exec
UPDATE connector_status
SET request = sqlc.arg(request)
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = sqlc.arg(identity_key)
    AND subprotocol = sqlc.arg(subprotocol)
    AND evse_id = sqlc.arg(evse_id)
    AND connector_id = sqlc.arg(connector_id);

-- A signed reading can hold the identity of the driver and of the meter.
-- A customData can hold anything. The other readings hold no personal data, so
-- the queries of meter values leave them out.
-- name: ListSignedConnectorMeterValues :many
SELECT subprotocol, evse_id, connector_id, request
FROM connector_meter_value
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = sqlc.arg(identity_key)
    AND request::text ~ 'SignedData|signedMeterValue|customData';

-- name: SetConnectorMeterValue :exec
UPDATE connector_meter_value
SET request = sqlc.arg(request)
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = sqlc.arg(identity_key)
    AND subprotocol = sqlc.arg(subprotocol)
    AND evse_id = sqlc.arg(evse_id)
    AND connector_id = sqlc.arg(connector_id);

-- name: ListSignedTransactionMeterValues :many
SELECT subprotocol, transaction_id, position, request
FROM transaction_meter_value
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = sqlc.arg(identity_key)
    AND request::text LIKE '%SignedData%';

-- name: SetTransactionMeterValue :exec
UPDATE transaction_meter_value
SET request = sqlc.arg(request)
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = sqlc.arg(identity_key)
    AND subprotocol = sqlc.arg(subprotocol)
    AND transaction_id = sqlc.arg(transaction_id)
    AND position = sqlc.arg(position);

-- name: ListTransactionMessages :many
SELECT
    subprotocol, transaction_id, start_request, start_response, stop_request
FROM transaction
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = sqlc.arg(identity_key)
    AND (subprotocol, transaction_id)
        > (sqlc.arg(after_subprotocol)::text, sqlc.arg(after_id)::text)
ORDER BY subprotocol, transaction_id
LIMIT sqlc.arg(max_count);

-- name: SetTransactionMessages :exec
UPDATE transaction
SET start_request = sqlc.arg(start_request),
    start_response = sqlc.arg(start_response),
    stop_request = sqlc.arg(stop_request)
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = sqlc.arg(identity_key)
    AND subprotocol = sqlc.arg(subprotocol)
    AND transaction_id = sqlc.arg(transaction_id);

-- name: ListTransactionEvents :many
SELECT transaction_position, seq_no, transaction_event.request
FROM transaction_event
JOIN transaction ON transaction.position = transaction_position
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = sqlc.arg(identity_key)
    AND (transaction_position, seq_no)
        > (sqlc.arg(after_position)::bigint, sqlc.arg(after_seq_no)::integer)
ORDER BY transaction_position, seq_no
LIMIT sqlc.arg(max_count);

-- name: SetTransactionEvent :exec
UPDATE transaction_event
SET request = sqlc.arg(request)
WHERE transaction_position = sqlc.arg(transaction_position)
    AND seq_no = sqlc.arg(seq_no);

-- name: ListStationEvents :many
SELECT event_id, payload
FROM event
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = sqlc.arg(identity_key)
    AND subprotocol = sqlc.arg(subprotocol)
    AND event_id > sqlc.arg(after_id)
ORDER BY event_id
LIMIT sqlc.arg(max_count);

-- SetEventPayloads takes a JSON list of {"id": 1, "payload": "<base64>"}, so
-- that a station with many events needs few statements.
-- name: SetEventPayloads :exec
UPDATE event
SET payload = decode(item ->> 'payload', 'base64')
FROM jsonb_array_elements(sqlc.arg(events)::jsonb) AS item
WHERE event_id = (item ->> 'id')::bigint;
