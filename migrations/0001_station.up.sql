-- The station registry (package registry). A station is a Charge Point in
-- OCPP 1.6 and a Charging Station in OCPP 2.0.1 and 2.1.
--
-- identity: the station identity from the websocket URL path
--   (OCPP-J section 3.1.1), as the station sent it.
-- identity_key: lower(identity), the key. The identity is an
--   identifierString in OCPP 2.0.1 and 2.1, which is case-insensitive
--   (Part 2, primitive datatypes). The OCPP 1.6 spec states no case rule;
--   using the same key for 1.6 is a Proposal. The version engines key
--   their aggregates the same way.
-- subprotocol: the websocket subprotocol of the last connection; empty
--   until the station connects.
-- security_profile: the highest security profile the station has used;
--   0 until one is recorded.
CREATE TABLE ocpp.station (
    identity_key text PRIMARY KEY CHECK (identity_key = lower(identity)),
    identity text NOT NULL,
    subprotocol text NOT NULL DEFAULT '',
    security_profile smallint NOT NULL DEFAULT 0
        CHECK (security_profile BETWEEN 0 AND 3)
);
