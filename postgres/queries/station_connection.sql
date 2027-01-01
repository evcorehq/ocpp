-- name: GetConnection :one
SELECT
    identity, connection_id, gateway_id, boot_id, subprotocol,
    pending_profile, open, ending
FROM station_connection
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = lower(sqlc.arg(identity)::text);

-- name: ListOpenConnections :many
SELECT
    identity, connection_id, gateway_id, boot_id, subprotocol,
    pending_profile
FROM station_connection
WHERE gateway_id = sqlc.arg(gateway_id)
    AND open
    AND operator_id = sqlc.arg(operator_id)
ORDER BY identity_key;

-- ListOperatorsOf returns the slugs of the operators with a station that has
-- an open connection on a gateway node.
-- name: ListOperatorsOf :many
SELECT operator.slug
FROM operator
WHERE EXISTS (
    SELECT 1
    FROM station_connection
    WHERE station_connection.gateway_id = sqlc.arg(gateway_id)
        AND station_connection.open
        AND station_connection.operator_id = operator.operator_id
)
ORDER BY operator.slug;

-- ListConnected returns the identities of the list whose station has an open
-- connection. identities is a JSON array of text.
-- name: ListConnected :many
SELECT name.value::text AS identity
FROM json_array_elements_text(sqlc.arg(identities)::json) AS name
WHERE EXISTS (
    SELECT 1
    FROM station_connection
    WHERE open
        AND operator_id = sqlc.arg(operator_id)
        AND identity_key = lower(name.value)
);

-- name: OpenConnection :exec
INSERT INTO station_connection (
    operator_id, identity_key, identity, connection_id, gateway_id,
    boot_id, subprotocol, pending_profile, open
)
VALUES (
    sqlc.arg(operator_id),
    lower(sqlc.arg(identity)::text),
    sqlc.arg(identity),
    sqlc.arg(connection_id),
    sqlc.arg(gateway_id),
    sqlc.arg(boot_id),
    sqlc.arg(subprotocol),
    sqlc.arg(pending_profile),
    true
)
ON CONFLICT (operator_id, identity_key) DO UPDATE
SET identity = excluded.identity,
    connection_id = excluded.connection_id,
    gateway_id = excluded.gateway_id,
    boot_id = excluded.boot_id,
    subprotocol = excluded.subprotocol,
    pending_profile = excluded.pending_profile,
    open = true,
    ending = false;

-- SettleConnection takes the pending profile of an open connection away.
-- name: SettleConnection :exec
UPDATE station_connection
SET pending_profile = 0
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = lower(sqlc.arg(identity)::text)
    AND connection_id = sqlc.arg(connection_id)
    AND gateway_id = sqlc.arg(gateway_id)
    AND open;

-- EndConnection notes that a core ends an open connection.
-- name: EndConnection :exec
UPDATE station_connection
SET ending = true
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = lower(sqlc.arg(identity)::text)
    AND connection_id = sqlc.arg(connection_id)
    AND gateway_id = sqlc.arg(gateway_id)
    AND open;

-- name: CloseConnection :execrows
UPDATE station_connection
SET open = false
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = lower(sqlc.arg(identity)::text)
    AND connection_id = sqlc.arg(connection_id)
    AND gateway_id = sqlc.arg(gateway_id)
    AND open;
