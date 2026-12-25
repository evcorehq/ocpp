-- What the engine of OCPP 2.0.1 keeps, in the tables that every version
-- shares (docs/adr/0027).

-- triggered: the messages that the CSMS asked the station for since the last
--   BootNotification answer, as a list of Actions. A station with status
--   Pending may send only those (OCPP 2.0.1 Part 2, B02.FR.02). It stays
--   empty in OCPP 1.6.
ALTER TABLE station_state
    ADD COLUMN triggered json NOT NULL DEFAULT '[]';

-- evse_id: the EVSE of the connector in OCPP 2.0.1 and 2.1; 0 in OCPP 1.6,
--   which has no EVSE.
ALTER TABLE connector_status
    ADD COLUMN evse_id integer NOT NULL DEFAULT 0,
    DROP CONSTRAINT connector_status_pkey,
    ADD PRIMARY KEY (identity_key, subprotocol, evse_id, connector_id);

-- A MeterValues request of OCPP 2.0.1 names the EVSE and no connector, so
-- connector_id is 0 and request holds the whole message.
ALTER TABLE connector_meter_value
    ADD COLUMN evse_id integer NOT NULL DEFAULT 0,
    DROP CONSTRAINT connector_meter_value_pkey,
    ADD PRIMARY KEY (identity_key, subprotocol, evse_id, connector_id);

-- position: the order in which the CSMS first heard of the transactions.
--   There are gaps.
-- start_request, stop_request: in OCPP 2.0.1, the TransactionEvent requests
--   with eventType Started and Ended, or JSON null for one that the CSMS has
--   not received.
-- start_response: JSON null in OCPP 2.0.1.
--
-- The transactionId of OCPP 2.0.1 is an identifierString, so its case does
-- not count.
ALTER TABLE transaction
    ADD COLUMN position bigint NOT NULL GENERATED ALWAYS AS IDENTITY,
    DROP CONSTRAINT transaction_pkey,
    ADD PRIMARY KEY (position);

CREATE UNIQUE INDEX transaction_id_key
    ON transaction (identity_key, subprotocol, lower(transaction_id));

CREATE INDEX transaction_position
    ON transaction (identity_key, subprotocol, position);

-- The TransactionEvent requests of OCPP 2.0.1 with eventType Updated.
--
-- transaction_position: the position of the transaction.
CREATE TABLE transaction_event (
    transaction_position bigint NOT NULL REFERENCES transaction (position),
    seq_no integer NOT NULL,
    request json NOT NULL,
    PRIMARY KEY (transaction_position, seq_no)
);

-- The device model of each station: the last report of each variable
-- (NotifyReport, OCPP 2.0.1 Part 2, use cases B07 and B08).
--
-- variable_key: names the variable and its component. Its order is the order
--   of the Data API.
-- report: a ReportDataType, as JSON in the names of the spec.
CREATE TABLE device_variable (
    identity_key text NOT NULL,
    subprotocol text NOT NULL,
    variable_key text COLLATE "C" NOT NULL,
    report json NOT NULL,
    PRIMARY KEY (identity_key, subprotocol, variable_key)
);
