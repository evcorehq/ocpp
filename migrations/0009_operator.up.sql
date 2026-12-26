-- One engine can serve several operators, the companies that run the
-- stations (docs/adr/0040). Every row about a station names its operator, so
-- two operators can use the same station identity.
--
-- operator_id: a UUID that the engine makes. The one of the default operator
--   is fixed.
-- name: the name for people.
-- slug: the form of the name that is valid in a host name. The stations
--   connect to that subdomain, so it never changes.
-- decider_address: the Decider of the CSMS of the operator, as host:port;
--   empty when it has none.
-- token_hash: the SHA-256 hash of the API token. The core program sets the
--   token and the Decider of the default operator when it starts, from its
--   settings; the token is null until then.
CREATE TABLE operator (
    operator_id text PRIMARY KEY,
    name text NOT NULL,
    slug text NOT NULL UNIQUE
        CHECK (slug ~ '^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$'),
    decider_address text NOT NULL DEFAULT '',
    token_hash bytea UNIQUE
);

INSERT INTO operator (operator_id, name, slug)
VALUES ('00000000-0000-7000-8000-000000000000', 'Default', 'default');

-- The rows from before this migration belong to the default operator. After
-- it, each statement must name the operator, so the columns lose their
-- default.
--
-- Only station has a foreign key: it stops a new station for an operator that
-- is being deleted. The other tables have none, for the reason that
-- 0002_station_session gives.
ALTER TABLE station
    ADD COLUMN operator_id text NOT NULL
        DEFAULT '00000000-0000-7000-8000-000000000000'
        REFERENCES operator (operator_id),
    DROP CONSTRAINT station_pkey,
    ADD PRIMARY KEY (operator_id, identity_key);
ALTER TABLE station ALTER COLUMN operator_id DROP DEFAULT;

ALTER TABLE station_connection
    ADD COLUMN operator_id text NOT NULL
        DEFAULT '00000000-0000-7000-8000-000000000000',
    DROP CONSTRAINT station_connection_pkey,
    ADD PRIMARY KEY (operator_id, identity_key);
ALTER TABLE station_connection ALTER COLUMN operator_id DROP DEFAULT;

ALTER TABLE station_session
    ADD COLUMN operator_id text NOT NULL
        DEFAULT '00000000-0000-7000-8000-000000000000',
    DROP CONSTRAINT station_session_pkey,
    ADD PRIMARY KEY (operator_id, identity_key);
ALTER TABLE station_session ALTER COLUMN operator_id DROP DEFAULT;

ALTER TABLE station_message_id
    ADD COLUMN operator_id text NOT NULL
        DEFAULT '00000000-0000-7000-8000-000000000000',
    DROP CONSTRAINT station_message_id_pkey,
    ADD PRIMARY KEY (
        operator_id, identity_key, connection_id, sender, message_id
    );
ALTER TABLE station_message_id ALTER COLUMN operator_id DROP DEFAULT;

ALTER TABLE station_state
    ADD COLUMN operator_id text NOT NULL
        DEFAULT '00000000-0000-7000-8000-000000000000',
    DROP CONSTRAINT station_state_pkey,
    ADD PRIMARY KEY (operator_id, identity_key);
ALTER TABLE station_state ALTER COLUMN operator_id DROP DEFAULT;

ALTER TABLE connector_status
    ADD COLUMN operator_id text NOT NULL
        DEFAULT '00000000-0000-7000-8000-000000000000',
    DROP CONSTRAINT connector_status_pkey,
    ADD PRIMARY KEY (
        operator_id, identity_key, subprotocol, evse_id, connector_id
    );
ALTER TABLE connector_status ALTER COLUMN operator_id DROP DEFAULT;

ALTER TABLE connector_meter_value
    ADD COLUMN operator_id text NOT NULL
        DEFAULT '00000000-0000-7000-8000-000000000000',
    DROP CONSTRAINT connector_meter_value_pkey,
    ADD PRIMARY KEY (
        operator_id, identity_key, subprotocol, evse_id, connector_id
    );
ALTER TABLE connector_meter_value ALTER COLUMN operator_id DROP DEFAULT;

ALTER TABLE transaction
    ADD COLUMN operator_id text NOT NULL
        DEFAULT '00000000-0000-7000-8000-000000000000';
ALTER TABLE transaction ALTER COLUMN operator_id DROP DEFAULT;

DROP INDEX transaction_id_key;
DROP INDEX transaction_position;

CREATE UNIQUE INDEX transaction_id_key
    ON transaction (
        operator_id, identity_key, subprotocol, lower(transaction_id)
    );

CREATE INDEX transaction_position
    ON transaction (operator_id, identity_key, subprotocol, position);

ALTER TABLE transaction_meter_value
    ADD COLUMN operator_id text NOT NULL
        DEFAULT '00000000-0000-7000-8000-000000000000',
    DROP CONSTRAINT transaction_meter_value_pkey,
    ADD PRIMARY KEY (
        operator_id, identity_key, subprotocol, transaction_id, position
    );
ALTER TABLE transaction_meter_value ALTER COLUMN operator_id DROP DEFAULT;

ALTER TABLE event
    ADD COLUMN operator_id text NOT NULL
        DEFAULT '00000000-0000-7000-8000-000000000000',
    DROP CONSTRAINT event_source_key,
    ADD UNIQUE (operator_id, source);
ALTER TABLE event ALTER COLUMN operator_id DROP DEFAULT;

DROP INDEX event_identity;

CREATE INDEX event_identity ON event (operator_id, identity_key);

-- The event stream of one operator reads only its own events.
CREATE INDEX event_stream ON event (operator_id, subprotocol, event_id);

ALTER TABLE device_variable
    ADD COLUMN operator_id text NOT NULL
        DEFAULT '00000000-0000-7000-8000-000000000000',
    DROP CONSTRAINT device_variable_pkey,
    ADD PRIMARY KEY (operator_id, identity_key, subprotocol, variable_key);
ALTER TABLE device_variable ALTER COLUMN operator_id DROP DEFAULT;
