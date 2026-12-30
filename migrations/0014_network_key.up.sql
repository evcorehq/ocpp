-- The passwords of the network profiles of a station (OCPP 2.1, B09.FR.16 and
-- B09.FR.18), and the answers that a repeated CALL gets again.
--
-- network_keys: the password of each network profile that has its own:
--   [{"slot": "1", "keyHash": "..."}].
-- active_slot: the slot of the password of the last connection; empty when it
--   was the one of the station.
ALTER TABLE station
    ADD COLUMN network_keys json NOT NULL DEFAULT '[]',
    ADD COLUMN active_slot text NOT NULL DEFAULT '';

-- sent: the last answers that went to the station, oldest first. A CALL of OCPP
-- 2.0.1 and 2.1 can come again with its message ID (OCPP-J 2.0.1 section
-- 4.1.4).
ALTER TABLE station_session
    ADD COLUMN sent json NOT NULL DEFAULT '[]';

-- event.source holds a hash of the event with its idTag, and the other fields
-- of the event stay readable. So the hash gives the idTag of a deleted station
-- back, which docs/adr/0033 rules out.
UPDATE event SET source = NULL
FROM station
WHERE station.operator_id = event.operator_id
    AND station.identity_key = event.identity_key
    AND station.deleted_at IS NOT NULL
    AND event.source IS NOT NULL;

-- The history of a station is read in the order of its event ids.
DROP INDEX event_identity;
CREATE INDEX event_identity ON event (operator_id, identity_key, event_id);

-- The Data API reads the transactions of OCPP 1.6 in the order of their ids.
CREATE INDEX transaction_id_order ON transaction (
    operator_id, identity_key, subprotocol,
    length(transaction_id), transaction_id COLLATE "C"
);
