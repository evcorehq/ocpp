-- name: GetStationState :one
SELECT identity, registration_status, boot_request, triggered
FROM station_state
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = lower(sqlc.arg(identity)::text)
    AND subprotocol = sqlc.arg(subprotocol);

-- name: PutStationState :exec
INSERT INTO station_state (
    operator_id, identity_key, identity, subprotocol, registration_status,
    boot_request, triggered
)
VALUES (
    sqlc.arg(operator_id),
    lower(sqlc.arg(identity)::text),
    sqlc.arg(identity),
    sqlc.arg(subprotocol),
    sqlc.arg(registration_status),
    sqlc.arg(boot_request),
    sqlc.arg(triggered)
)
ON CONFLICT (operator_id, identity_key) DO UPDATE
SET identity = excluded.identity,
    subprotocol = excluded.subprotocol,
    registration_status = excluded.registration_status,
    boot_request = excluded.boot_request,
    triggered = excluded.triggered;

-- name: ListConnectorStatuses :many
SELECT request, received_at
FROM connector_status
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = lower(sqlc.arg(identity)::text)
    AND subprotocol = sqlc.arg(subprotocol)
ORDER BY evse_id, connector_id;

-- PutConnectorStatus writes nothing when the row is the same, because a
-- save holds every connector and mostly one has changed.
-- name: PutConnectorStatus :exec
INSERT INTO connector_status AS kept (
    operator_id, identity_key, subprotocol, evse_id, connector_id, request,
    received_at
)
VALUES (
    sqlc.arg(operator_id),
    lower(sqlc.arg(identity)::text),
    sqlc.arg(subprotocol),
    sqlc.arg(evse_id),
    sqlc.arg(connector_id),
    sqlc.arg(request),
    sqlc.arg(received_at)
)
ON CONFLICT (
    operator_id, identity_key, subprotocol, evse_id, connector_id
) DO UPDATE
SET request = excluded.request,
    received_at = excluded.received_at
WHERE (kept.request::text, kept.received_at)
    IS DISTINCT FROM (excluded.request::text, excluded.received_at);

-- name: ListConnectorMeterValues :many
SELECT request
FROM connector_meter_value
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = lower(sqlc.arg(identity)::text)
    AND subprotocol = sqlc.arg(subprotocol)
ORDER BY evse_id, connector_id;

-- PutConnectorMeterValue writes nothing when the row is the same.
-- name: PutConnectorMeterValue :exec
INSERT INTO connector_meter_value AS kept (
    operator_id, identity_key, subprotocol, evse_id, connector_id, request
)
VALUES (
    sqlc.arg(operator_id),
    lower(sqlc.arg(identity)::text),
    sqlc.arg(subprotocol),
    sqlc.arg(evse_id),
    sqlc.arg(connector_id),
    sqlc.arg(request)
)
ON CONFLICT (
    operator_id, identity_key, subprotocol, evse_id, connector_id
) DO UPDATE
SET request = excluded.request
WHERE kept.request::text IS DISTINCT FROM excluded.request::text;
