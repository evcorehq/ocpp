-- pending_profile: the new security profile that the station used for the open
-- connection, when its Connect came so late that the gateway had probably
-- refused it. The first frame makes it the profile of the station (OCPP 1.6
-- Security Whitepaper, A05.FR.08 and A05.FR.09). 0: nothing waits.
ALTER TABLE station_connection
    ADD COLUMN pending_profile integer NOT NULL DEFAULT 0
        CHECK (pending_profile BETWEEN 0 AND 3);
