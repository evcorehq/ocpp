-- The number of times that the session was saved (ocppcore.Session.Revision).
-- A save names the revision that it replaces, so a core that lost its hold on
-- the station never undoes the work of another one.
ALTER TABLE station_session
    ADD COLUMN revision bigint NOT NULL DEFAULT 1;
ALTER TABLE station_session ALTER COLUMN revision DROP DEFAULT;
