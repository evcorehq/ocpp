-- name: GetStation :one
SELECT
    identity, subprotocol, security_profile, authorization_key_hash,
    key_changes, profile_changes, serial_number, organization_name,
    network_keys, active_slot
FROM station
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = lower(sqlc.arg(identity)::text)
    AND deleted_at IS NULL;

-- LockStation reads the station and keeps every other change of it waiting
-- until the end of the transaction.
-- name: LockStation :one
SELECT
    identity, subprotocol, security_profile, authorization_key_hash,
    key_changes, profile_changes, serial_number, organization_name,
    network_keys, active_slot
FROM station
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = lower(sqlc.arg(identity)::text)
    AND deleted_at IS NULL
FOR UPDATE;

-- HoldStation keeps the station from being deleted until the end of the
-- transaction. Other changes of it do not wait.
-- name: HoldStation :one
SELECT 1
FROM station
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = lower(sqlc.arg(identity)::text)
    AND deleted_at IS NULL
FOR KEY SHARE;

-- name: ListStations :many
SELECT
    identity, subprotocol, security_profile, authorization_key_hash,
    key_changes, profile_changes, serial_number, organization_name,
    network_keys, active_slot
FROM station
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key > lower(sqlc.arg(after)::text)
    AND deleted_at IS NULL
ORDER BY identity_key
LIMIT sqlc.arg(max_stations);

-- name: AddStation :execrows
INSERT INTO station (
    operator_id, identity_key, identity, subprotocol, security_profile,
    authorization_key_hash, key_changes, profile_changes, serial_number,
    organization_name, network_keys, active_slot
)
VALUES (
    sqlc.arg(operator_id),
    lower(sqlc.arg(identity)::text),
    sqlc.arg(identity),
    sqlc.arg(subprotocol),
    sqlc.arg(security_profile),
    sqlc.arg(authorization_key_hash),
    sqlc.arg(key_changes),
    sqlc.arg(profile_changes),
    sqlc.arg(serial_number),
    sqlc.arg(organization_name),
    sqlc.arg(network_keys),
    sqlc.arg(active_slot)
)
ON CONFLICT (operator_id, identity_key) DO NOTHING;

-- name: SetStation :exec
UPDATE station
SET subprotocol = sqlc.arg(subprotocol),
    security_profile = sqlc.arg(security_profile),
    authorization_key_hash = sqlc.arg(authorization_key_hash),
    key_changes = sqlc.arg(key_changes),
    profile_changes = sqlc.arg(profile_changes),
    serial_number = sqlc.arg(serial_number),
    organization_name = sqlc.arg(organization_name),
    network_keys = sqlc.arg(network_keys),
    active_slot = sqlc.arg(active_slot)
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = lower(sqlc.arg(identity)::text);

-- DeleteStation marks the station as deleted. The row takes the pseudonym,
-- so the identity is free for a new station.
-- name: DeleteStation :execrows
UPDATE station
SET identity_key = sqlc.arg(pseudonym)::text,
    identity = sqlc.arg(pseudonym)::text,
    authorization_key_hash = '',
    key_changes = '[]',
    profile_changes = '[]',
    serial_number = '',
    organization_name = '',
    network_keys = '[]',
    active_slot = '',
    deleted_at = now()
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = lower(sqlc.arg(identity)::text)
    AND deleted_at IS NULL;

-- MoveStationData removes the live connection of a station, and gives its
-- history the pseudonym. The device model describes the station and is no
-- history, and its values can name the station and its owner, so it goes. The
-- source of an event goes too: its hash would give the idTag back.
-- name: MoveStationData :exec
WITH
name AS (SELECT lower(sqlc.arg(identity)::text) AS identity_key),
connection AS (
    DELETE FROM station_connection
    WHERE operator_id = sqlc.arg(operator_id)
        AND identity_key = (SELECT identity_key FROM name)
),
session AS (
    DELETE FROM station_session
    WHERE operator_id = sqlc.arg(operator_id)
        AND identity_key = (SELECT identity_key FROM name)
),
message_id AS (
    DELETE FROM station_message_id
    WHERE operator_id = sqlc.arg(operator_id)
        AND identity_key = (SELECT identity_key FROM name)
),
device_model AS (
    DELETE FROM device_variable
    WHERE operator_id = sqlc.arg(operator_id)
        AND identity_key = (SELECT identity_key FROM name)
),
state AS (
    UPDATE station_state
    SET identity_key = sqlc.arg(pseudonym)::text,
        identity = sqlc.arg(pseudonym)::text
    WHERE operator_id = sqlc.arg(operator_id)
        AND identity_key = (SELECT identity_key FROM name)
),
status AS (
    UPDATE connector_status SET identity_key = sqlc.arg(pseudonym)::text
    WHERE operator_id = sqlc.arg(operator_id)
        AND identity_key = (SELECT identity_key FROM name)
),
meter_value AS (
    UPDATE connector_meter_value SET identity_key = sqlc.arg(pseudonym)::text
    WHERE operator_id = sqlc.arg(operator_id)
        AND identity_key = (SELECT identity_key FROM name)
),
transaction_value AS (
    UPDATE transaction_meter_value
    SET identity_key = sqlc.arg(pseudonym)::text
    WHERE operator_id = sqlc.arg(operator_id)
        AND identity_key = (SELECT identity_key FROM name)
),
charging AS (
    UPDATE transaction
    SET identity_key = sqlc.arg(pseudonym)::text,
        identity = sqlc.arg(pseudonym)::text
    WHERE operator_id = sqlc.arg(operator_id)
        AND identity_key = (SELECT identity_key FROM name)
)
UPDATE event SET identity_key = sqlc.arg(pseudonym)::text, source = NULL
WHERE event.operator_id = sqlc.arg(operator_id)
    AND event.identity_key = (SELECT identity_key FROM name);
