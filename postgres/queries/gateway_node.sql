-- name: PutNode :exec
INSERT INTO gateway_node (gateway_id, boot_id, beat_at)
VALUES (sqlc.arg(gateway_id), sqlc.arg(boot_id), now())
ON CONFLICT (gateway_id) DO UPDATE
SET boot_id = excluded.boot_id,
    beat_at = excluded.beat_at;

-- ListNodes returns the age of each node by the clock of the database, so the
-- clocks of the core instances do not count.
-- name: ListNodes :many
SELECT
    gateway_id,
    boot_id,
    (extract(epoch FROM now() - beat_at) * 1000)::bigint AS age_ms
FROM gateway_node
ORDER BY gateway_id;

-- DeleteNode removes a node with no heartbeat in the last age_ms.
-- name: DeleteNode :exec
DELETE FROM gateway_node
WHERE gateway_id = sqlc.arg(gateway_id)
    AND beat_at <= now() - sqlc.arg(age_ms)::bigint * interval '1 millisecond';
