-- DeleteStation keeps the history of a station without its personal data
-- (docs/adr/0033).
--
-- deleted_at: when the station was deleted; null for a station that may
--   connect. identity and identity_key of a deleted station are a random
--   pseudonym, and so are they in the rows of its history.
ALTER TABLE station
    ADD COLUMN deleted_at timestamptz;
