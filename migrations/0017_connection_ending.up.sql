-- ending: a core ends the open connection now. Its session may be gone
-- already, and no other core may start it again. Close keeps the mark, and a
-- new connection takes it away.
ALTER TABLE station_connection
    ADD COLUMN ending boolean NOT NULL DEFAULT false;
