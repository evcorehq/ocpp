-- The Events API has one stream for every OCPP version (docs/adr/0044), so it
-- reads the events of an operator in the order of their ids.
DROP INDEX event_stream;

CREATE INDEX event_stream ON event (operator_id, event_id);
