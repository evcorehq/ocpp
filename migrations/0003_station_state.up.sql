-- What each station reported: its boot, its connectors and its
-- transactions. The tables serve every OCPP version (docs/adr/0027).
--
-- identity_key is lower(identity) in each table, as in station.
-- subprotocol names the OCPP version of the message in the row, for example
--   'ocpp1.6'. An engine reads only the rows of its own version, because a
--   station can move to another one.
-- request and response hold the message as JSON, in the names of the spec.
--   They are json, not jsonb, which does not keep the text as written.

-- The last boot of a station (BootNotification, OCPP 1.6 section 4.2).
--
-- registration_status: the status of the last BootNotification answer;
--   empty before the first one.
-- boot_request: the last BootNotification request, or JSON null.
CREATE TABLE station_state (
    identity_key text PRIMARY KEY CHECK (identity_key = lower(identity)),
    identity text NOT NULL,
    subprotocol text NOT NULL,
    registration_status text NOT NULL,
    boot_request json NOT NULL
);

-- The last status report of each connector (StatusNotification, OCPP 1.6
-- section 4.9). Connector 0 is the station itself.
CREATE TABLE connector_status (
    identity_key text NOT NULL,
    subprotocol text NOT NULL,
    connector_id integer NOT NULL,
    request json NOT NULL,
    received_at timestamptz NOT NULL,
    PRIMARY KEY (identity_key, subprotocol, connector_id)
);

-- The newest meter value of each connector outside a transaction
-- (MeterValues, OCPP 1.6 section 4.7). Connector 0 is the main meter.
--
-- request: a MeterValues request that holds that one value.
CREATE TABLE connector_meter_value (
    identity_key text NOT NULL,
    subprotocol text NOT NULL,
    connector_id integer NOT NULL,
    request json NOT NULL,
    PRIMARY KEY (identity_key, subprotocol, connector_id)
);

-- The transactionId that the CSMS gives in OCPP 1.6 (section 4.8). One
-- sequence serves every station. An OCPP 1.6 integer has 32 bits.
CREATE SEQUENCE transaction_id_seq AS integer;

-- The transactions.
--
-- transaction_id: a number in OCPP 1.6, a string in OCPP 2.0.1 and 2.1.
-- start_request, start_response: StartTransaction (OCPP 1.6 section 4.8).
-- stop_request: StopTransaction (section 4.10), or JSON null while the
--   transaction runs.
CREATE TABLE transaction (
    identity_key text NOT NULL CHECK (identity_key = lower(identity)),
    identity text NOT NULL,
    subprotocol text NOT NULL,
    transaction_id text NOT NULL,
    start_request json NOT NULL,
    start_response json NOT NULL,
    stop_request json NOT NULL,
    PRIMARY KEY (identity_key, subprotocol, transaction_id)
);

-- The meter values of each transaction, in the order of receipt: position
-- counts from 0.
--
-- request: a MeterValues request that holds one value.
CREATE TABLE transaction_meter_value (
    identity_key text NOT NULL,
    subprotocol text NOT NULL,
    transaction_id text NOT NULL,
    position integer NOT NULL,
    request json NOT NULL,
    PRIMARY KEY (identity_key, subprotocol, transaction_id, position)
);
