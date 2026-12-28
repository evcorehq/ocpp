# migrations

[![Go Reference](https://pkg.go.dev/badge/github.com/evcorehq/ocpp/migrations.svg)](https://pkg.go.dev/github.com/evcorehq/ocpp/migrations)

Package `migrations` holds the tables of the engine: one data model for the
three OCPP versions. The core calls `Up` when it starts, so an operator runs
nothing by hand.

```go
err := migrations.Up(ctx, database)
```

## The files

| File | What it adds |
| --- | --- |
| `0001_station.up.sql` | The registry of the stations |
| `0002_station_session.up.sql` | The connection and the OCPP-J session of each station |
| `0003_station_state.up.sql` | What each station reported: boot, connectors, transactions |
| `0004_event.up.sql` | The events for the CSMS |
| `0005_station_credentials.up.sql` | The password and the security profile |
| `0006_station_deleted.up.sql` | The history of a deleted station, without personal data |
| `0007_station_certificate_subject.up.sql` | What the certificate of a station must hold |
| `0008_ocpp201_state.up.sql` | What OCPP 2.0.1 and 2.1 add |
| `0009_operator.up.sql` | The operators |
| `0010_session_revision.up.sql` | The number of saves of a session, against lost updates |
| `0011_gateway_node.up.sql` | The heartbeat of each gateway node |

## Add a migration

1. Add `NNNN_name.up.sql` with the next number. Never change a released file.
2. Change the queries in [`postgres/queries`](../postgres/queries), and generate
   the code again (see [`postgres`](../postgres)).
3. Test the change on a database that has rows: see
   `operator_integration_test.go`.

There are no down files. To go back, restore a backup. The main README says how
to [repair a failed migration](../README.md#migrations).

[Back to ocpp](../README.md)
