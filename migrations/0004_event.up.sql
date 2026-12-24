-- The events that the engine sends to the CSMS (Events API). A store writes
-- an event in the same transaction as the change it describes, so no event
-- is lost and none is sent for a change that did not happen.
--
-- event_id: the order of the stream. A writer holds an advisory lock from
--   the id to its commit, so the ids become visible in order, and a reader
--   that goes on after the last id it saw misses none. A rolled back
--   transaction leaves a gap.
-- subprotocol: the OCPP version of the event, for example 'ocpp1.6'.
-- source: names the cause of an event that a repeated message must not
--   write twice; null when the store needs no such check.
-- payload: the event as the protobuf message Event of that version's Events
--   API, without its id.
CREATE TABLE event (
    event_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    subprotocol text NOT NULL,
    source text UNIQUE,
    payload bytea NOT NULL
);
