-- name: GetStation :one
SELECT identity, subprotocol, security_profile
FROM station
WHERE identity_key = lower(sqlc.arg(identity)::text);

-- name: PutStation :exec
INSERT INTO station (identity_key, identity, subprotocol, security_profile)
VALUES (
    lower(sqlc.arg(identity)::text),
    sqlc.arg(identity),
    sqlc.arg(subprotocol),
    sqlc.arg(security_profile)
)
ON CONFLICT (identity_key) DO UPDATE
SET identity = excluded.identity,
    subprotocol = excluded.subprotocol,
    security_profile = excluded.security_profile;
