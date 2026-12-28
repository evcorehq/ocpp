-- gateway_node holds the last heartbeat of each gateway node. A heartbeat comes
-- through the queue (ADR 0043).
CREATE TABLE gateway_node (
    gateway_id text PRIMARY KEY,
    -- The boot id that the node made when it started.
    boot_id text NOT NULL,
    beat_at timestamptz NOT NULL
);

-- The run of the gateway node that holds the socket. A node that starts again
-- has another boot id.
ALTER TABLE station_connection
    ADD COLUMN boot_id text NOT NULL DEFAULT '';
ALTER TABLE station_connection ALTER COLUMN boot_id DROP DEFAULT;

-- The gateway nodes stopped for this upgrade. So their connections are gone,
-- and the core ends them with its next check of the nodes.
INSERT INTO gateway_node (gateway_id, boot_id, beat_at)
SELECT DISTINCT gateway_id, '', 'epoch'::timestamptz
FROM station_connection
WHERE open;

-- The queue is no longer in this database.
DROP TABLE IF EXISTS queue_message, queue_node, migration_queue;
