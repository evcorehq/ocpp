-- What the certificate of a station must hold in security profile 3 (OCPP 1.6
-- Security Whitepaper, A00.FR.404 and A00.FR.405).
--
-- serial_number: the serial number of the station, in the commonName.
-- organization_name: the name of the CPO, in the organizationName.
--
-- Both are empty for a station that has no certificate subject.
ALTER TABLE station
    ADD COLUMN serial_number text NOT NULL DEFAULT '',
    ADD COLUMN organization_name text NOT NULL DEFAULT '',
    ADD CHECK ((serial_number = '') = (organization_name = ''));
