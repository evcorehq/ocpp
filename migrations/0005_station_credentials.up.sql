-- The password and the security profile of each station (OCPP 1.6 Security
-- Whitepaper, section 2), and the station of each event.
--
-- station.security_profile is now the profile that the station must connect
-- with (A00.FR.002).
--
-- authorization_key_hash: the salted hash of the station's password
--   (A01.FR.08); empty when it has none.
-- key_changes: the new passwords that were sent to the station and are still
--   open, oldest first: [{"message_id": "...", "key_hash": "..."}].
-- profile_changes: the new security profiles that were sent to the station,
--   and that it has not connected with yet, oldest first:
--   [{"message_id": "...", "profile": 2}].
ALTER TABLE station
    ADD COLUMN authorization_key_hash text NOT NULL DEFAULT '',
    ADD COLUMN key_changes json NOT NULL DEFAULT '[]',
    ADD COLUMN profile_changes json NOT NULL DEFAULT '[]';

-- identity_key: the station of the event, so that its events go when the
--   station is deleted. Empty for an event from before this migration.
ALTER TABLE event
    ADD COLUMN identity_key text NOT NULL DEFAULT ''
        CHECK (identity_key = lower(identity_key));

CREATE INDEX event_identity ON event (identity_key);
