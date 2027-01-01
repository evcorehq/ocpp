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

-- SetTransactionMeterValues takes one JSON list for each column, and changes one
-- row for each index of the lists. So a station with many rows needs few
-- statements. SetTransactionMessages and SetTransactionEvents do the same.
-- name: SetTransactionMeterValues :exec
UPDATE transaction_meter_value AS kept
SET request = changed.request
FROM ROWS FROM (
    json_array_elements_text(sqlc.arg(subprotocols)::json),
    json_array_elements_text(sqlc.arg(transaction_ids)::json),
    json_array_elements_text(sqlc.arg(positions)::json),
    json_array_elements(sqlc.arg(requests)::json)
) AS changed (subprotocol, transaction_id, position, request)
WHERE kept.operator_id = sqlc.arg(operator_id)
    AND kept.identity_key = sqlc.arg(identity_key)
    AND kept.subprotocol = changed.subprotocol
    AND kept.transaction_id = changed.transaction_id
    AND kept.position = changed.position::integer;

-- name: ListTransactionMessages :many
SELECT
    position, subprotocol, transaction_id, start_request, start_response,
    stop_request
FROM transaction
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = sqlc.arg(identity_key)
    AND (subprotocol, transaction_id)
        > (sqlc.arg(after_subprotocol)::text, sqlc.arg(after_id)::text)
ORDER BY subprotocol, transaction_id
LIMIT sqlc.arg(max_count);

-- name: SetTransactionMessages :exec
UPDATE transaction AS kept
SET start_request = changed.start_request,
    start_response = changed.start_response,
    stop_request = changed.stop_request
FROM ROWS FROM (
    json_array_elements_text(sqlc.arg(positions)::json),
    json_array_elements(sqlc.arg(start_requests)::json),
    json_array_elements(sqlc.arg(start_responses)::json),
    json_array_elements(sqlc.arg(stop_requests)::json)
) AS changed (position, start_request, start_response, stop_request)
WHERE kept.position = changed.position::bigint;

-- ListTransactionEvents lists the events of the transactions at a JSON list of
-- positions, after one event. The LATERAL query reads the events of one
-- transaction at a time by the primary key. A plain join can read the events of
-- every other station that lie between them. The order is that of the list of
-- positions, so PostgreSQL stops at a full page and leaves the rest unread.
-- name: ListTransactionEvents :many
SELECT listed.transaction_position, listed.seq_no, listed.request
FROM (
    SELECT item::bigint AS position
    FROM json_array_elements_text(sqlc.arg(positions)::json) AS item
    WHERE item::bigint >= sqlc.arg(after_position)::bigint
    ORDER BY item::bigint
) AS wanted
CROSS JOIN LATERAL (
    SELECT kept.transaction_position, kept.seq_no, kept.request
    FROM transaction_event AS kept
    WHERE kept.transaction_position = wanted.position
        AND kept.seq_no > CASE wanted.position
            WHEN sqlc.arg(after_position)::bigint
                THEN sqlc.arg(after_seq_no)::bigint
            ELSE -9223372036854775808
        END
    ORDER BY kept.seq_no
    LIMIT sqlc.arg(max_count)
) AS listed
ORDER BY wanted.position, listed.seq_no
LIMIT sqlc.arg(max_count);

-- name: SetTransactionEvents :exec
UPDATE transaction_event AS kept
SET request = changed.request
FROM ROWS FROM (
    json_array_elements_text(sqlc.arg(positions)::json),
    json_array_elements_text(sqlc.arg(seq_nos)::json),
    json_array_elements(sqlc.arg(requests)::json)
) AS changed (position, seq_no, request)
WHERE kept.transaction_position = changed.position::bigint
    AND kept.seq_no = changed.seq_no::integer;

-- name: ListStationEvents :many
SELECT event_id, subprotocol, payload
FROM event
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = sqlc.arg(identity_key)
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
