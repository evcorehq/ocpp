-- name: GetConnection :one
SELECT identity, connection_id, gateway_id, subprotocol, open
FROM station_connection
WHERE identity_key = lower(sqlc.arg(identity)::text);

-- name: ListOpenConnections :many
SELECT identity, connection_id, gateway_id, subprotocol
FROM station_connection
WHERE gateway_id = sqlc.arg(gateway_id) AND open
ORDER BY identity_key;

-- ListConnected returns the identities of the list whose station has an open
-- connection. identities is a JSON array of text.
-- name: ListConnected :many
SELECT name.value::text AS identity
FROM json_array_elements_text(sqlc.arg(identities)::json) AS name
WHERE EXISTS (
    SELECT 1
    FROM station_connection
    WHERE open AND identity_key = lower(name.value)
);

-- name: OpenConnection :exec
INSERT INTO station_connection (
    identity_key, identity, connection_id, gateway_id, subprotocol, open
)
VALUES (
    lower(sqlc.arg(identity)::text),
    sqlc.arg(identity),
    sqlc.arg(connection_id),
    sqlc.arg(gateway_id),
    sqlc.arg(subprotocol),
    true
)
ON CONFLICT (identity_key) DO UPDATE
SET identity = excluded.identity,
    connection_id = excluded.connection_id,
    gateway_id = excluded.gateway_id,
    subprotocol = excluded.subprotocol,
    open = true;

-- name: CloseConnection :execrows
UPDATE station_connection
SET open = false
WHERE identity_key = lower(sqlc.arg(identity)::text)
    AND connection_id = sqlc.arg(connection_id)
    AND gateway_id = sqlc.arg(gateway_id)
    AND open;
