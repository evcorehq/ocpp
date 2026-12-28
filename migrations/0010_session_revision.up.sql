-- The save that the row holds (ocppcore.Session.Revision). A save names the
-- revision that it replaces, so a core that lost its hold on the station never
-- undoes the work of another one.
--
-- Every save takes a new number, so a revision never comes back after the
-- session of a station is deleted.
CREATE SEQUENCE station_session_revision_seq AS bigint;
ALTER TABLE station_session
    ADD COLUMN revision bigint NOT NULL
        DEFAULT nextval('station_session_revision_seq');
ALTER TABLE station_session ALTER COLUMN revision DROP DEFAULT;
ALTER SEQUENCE station_session_revision_seq
    OWNED BY station_session.revision;
