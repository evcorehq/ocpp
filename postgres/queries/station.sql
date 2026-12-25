-- name: GetStation :one
SELECT
    identity, subprotocol, security_profile, authorization_key_hash,
    key_changes, profile_changes
FROM station
WHERE identity_key = lower(sqlc.arg(identity)::text);

-- LockStation reads the station and keeps every other change of it waiting
-- until the end of the transaction.
-- name: LockStation :one
SELECT
    identity, subprotocol, security_profile, authorization_key_hash,
    key_changes, profile_changes
FROM station
WHERE identity_key = lower(sqlc.arg(identity)::text)
FOR UPDATE;

-- name: ListStations :many
SELECT
    identity, subprotocol, security_profile, authorization_key_hash,
    key_changes, profile_changes
FROM station
WHERE identity_key > lower(sqlc.arg(after)::text)
ORDER BY identity_key
LIMIT sqlc.arg(max_stations);

-- name: AddStation :execrows
INSERT INTO station (
    identity_key, identity, subprotocol, security_profile,
    authorization_key_hash, key_changes, profile_changes
)
VALUES (
    lower(sqlc.arg(identity)::text),
    sqlc.arg(identity),
    sqlc.arg(subprotocol),
    sqlc.arg(security_profile),
    sqlc.arg(authorization_key_hash),
    sqlc.arg(key_changes),
    sqlc.arg(profile_changes)
)
ON CONFLICT (identity_key) DO NOTHING;

-- name: SetStation :exec
UPDATE station
SET subprotocol = sqlc.arg(subprotocol),
    security_profile = sqlc.arg(security_profile),
    authorization_key_hash = sqlc.arg(authorization_key_hash),
    key_changes = sqlc.arg(key_changes),
    profile_changes = sqlc.arg(profile_changes)
WHERE identity_key = lower(sqlc.arg(identity)::text);

-- name: DeleteStation :execrows
DELETE FROM station
WHERE identity_key = lower(sqlc.arg(identity)::text);

-- DeleteStationData removes everything that the engine keeps about a station
-- next to its row in station.
-- name: DeleteStationData :exec
WITH
name AS (SELECT lower(sqlc.arg(identity)::text) AS identity_key),
connection AS (
    DELETE FROM station_connection
    WHERE identity_key = (SELECT identity_key FROM name)
),
session AS (
    DELETE FROM station_session
    WHERE identity_key = (SELECT identity_key FROM name)
),
message_id AS (
    DELETE FROM station_message_id
    WHERE identity_key = (SELECT identity_key FROM name)
),
state AS (
    DELETE FROM station_state
    WHERE identity_key = (SELECT identity_key FROM name)
),
status AS (
    DELETE FROM connector_status
    WHERE identity_key = (SELECT identity_key FROM name)
),
meter_value AS (
    DELETE FROM connector_meter_value
    WHERE identity_key = (SELECT identity_key FROM name)
),
transaction_value AS (
    DELETE FROM transaction_meter_value
    WHERE identity_key = (SELECT identity_key FROM name)
),
charging AS (
    DELETE FROM transaction
    WHERE identity_key = (SELECT identity_key FROM name)
)
DELETE FROM event
WHERE identity_key = (SELECT identity_key FROM name);
