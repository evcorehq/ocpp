-- The connection and the OCPP-J session of each station. No table refers to
-- station with a foreign key: a frame that arrives after its station was
-- removed must not fail, because the queue would deliver it again for ever.
--
-- identity_key is lower(identity) in each table, as in station.

-- The last connection of a station (package link, docs/adr/0030 section 4).
--
-- identity: the station identity as sent on this connection.
-- connection_id, gateway_id: the socket and the gateway node that holds it.
-- subprotocol: the websocket subprotocol agreed for the connection.
-- open: false once the connection closed. The closed row keeps a late
--   message of that connection from opening it again.
CREATE TABLE station_connection (
    identity_key text PRIMARY KEY CHECK (identity_key = lower(identity)),
    identity text NOT NULL,
    connection_id text NOT NULL,
    gateway_id text NOT NULL,
    subprotocol text NOT NULL,
    open boolean NOT NULL
);

-- The core ends the open connections of a gateway node that is gone.
CREATE INDEX station_connection_open_gateway
    ON station_connection (gateway_id)
    WHERE open;

-- The OCPP-J session of a connection (ocppcore.Session).
--
-- call_timeout_ms: how long a CALL waits for its answer; 0 means the
--   default of ocppcore.
-- to_station: the CALL in flight to the station, or JSON null (OCPP-J 1.6
--   section 4.1.1).
-- from_station: the CALLs of the station that wait for an answer.
-- outbox: the frames that wait for the wire, in order.
--
-- The three lists are json, not jsonb: json keeps the text as written, and
-- jsonb refuses the escape \u0000, which a message ID may hold.
CREATE TABLE station_session (
    identity_key text PRIMARY KEY CHECK (identity_key = lower(identity)),
    identity text NOT NULL,
    connection_id text NOT NULL,
    subprotocol text NOT NULL,
    connected_at timestamptz NOT NULL,
    call_timeout_ms bigint NOT NULL,
    to_station json NOT NULL,
    from_station json NOT NULL,
    outbox json NOT NULL
);

-- The message IDs taken on each connection, so that a CALL delivered twice
-- is applied once (OCPP-J 1.6 section 4.1.4).
--
-- sender: 1 = the CSMS, 2 = the station (ocppcore.Direction).
-- message_id: the UTF-8 bytes of the message ID. text refuses the
--   character U+0000, which the spec allows.
CREATE TABLE station_message_id (
    identity_key text NOT NULL,
    connection_id text NOT NULL,
    sender smallint NOT NULL CHECK (sender IN (1, 2)),
    message_id bytea NOT NULL,
    PRIMARY KEY (identity_key, connection_id, sender, message_id)
);
