# postgres

```go
import "github.com/evcorehq/ocpp/postgres"
```

Package postgres implements the store ports of the core on PostgreSQL 19 or
later, so the core holds no state in memory and any core instance can serve any
station ([ADR
0012](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0012-stateless-core.md)).

- [Operators] is the [operator.Store] on the table operator.
- [Stations] is the [registry.Store] on the table station.
- [Connections] is the [link.Routes] store on the table station_connection.
- [Sessions] is the [ocppcore.SessionStore] on the tables station_session and
  station_message_id.
- [Nodes] is the [link.Nodes] store on the table gateway_node.
- [Store16], [Store201] and [Store21] are the store ports of the engines of OCPP
  1.6, 2.0.1 and 2.1: what the stations reported, the transactions and their
  events. The Data API of the version reads the same tables through its store.
- [EventLog16], [EventLog201] and [EventLog21] are the logs of the Events APIs
  on the table event.

Every store but Operators and Nodes works for one operator, whose id its
constructor takes. It reads and writes only the rows of that operator, so two
operators can use the same station identity ([ADR
0040](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0040-operators.md)).

The tables are part of the shared data model of every OCPP version ([ADR
0027](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0027-shared-data-model.md)).
Package migrations creates them: run migrations.Up on the database first. Every
store compares station identities without regard to case. The store of a version
reads and writes only the rows of that version: a row with the messages of
another version is not there for it.

The package reference also explains:

- [Getting started](https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#hdr-Getting_started)
- [The SQL](https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#hdr-The_SQL)

## Example

Add a station to the registry in PostgreSQL. This example has no output, because
it needs a database.

```go
package main

import (
    "context"
    "database/sql"
    "fmt"

    "github.com/evcorehq/ocpp/migrations"
    "github.com/evcorehq/ocpp/operator"
    "github.com/evcorehq/ocpp/postgres"
    "github.com/evcorehq/ocppcore/registry"
    _ "github.com/jackc/pgx/v5/stdlib" // the driver "pgx"
)

// databaseURL is the database of this example. Keep a password out of it: read
// it from PGPASSWORD or a password file.
const databaseURL = "postgres://ocpp@localhost:5432/ocpp"

// addStation adds a station to the default operator, on the tables that the
// migrations make.
func addStation(ctx context.Context, identity string) error {
    database, err := sql.Open("pgx", databaseURL)
    if err != nil {
        return fmt.Errorf("open: %w", err)
    }

    defer func() { _ = database.Close() }()

    err = migrations.Up(ctx, database)
    if err != nil {
        return fmt.Errorf("migrate: %w", err)
    }

    stations := postgres.NewStations(database, operator.DefaultID)

    err = stations.Create(ctx, registry.New(identity))
    if err != nil {
        return fmt.Errorf("create: %w", err)
    }

    return nil
}

// Add a station to the registry in PostgreSQL. This example has no output,
// because it needs a database.
func main() {
    err := addStation(context.Background(), "CS001")
    if err != nil {
        fmt.Println(err)
    }
}
```

## Reference

| Name | What it is |
| --- | --- |
| [`Connections`](https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#Connections) | Connections is the link.Routes store on the table station_connection. |
| [`NewConnections`](https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#NewConnections) | NewConnections returns the store of the station connections on database for the operator with the id. |
| [`EventLog16`](https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#EventLog16) | EventLog16 is the github.com/evcorehq/ocpp/grpc16/events.Log of the OCPP 1.6 Events API on the table event, which Store16 writes. |
| [`NewEventLog16`](https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#NewEventLog16) | NewEventLog16 returns the event log of OCPP 1.6 on database for the operator with the id. |
| [`EventLog201`](https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#EventLog201) | EventLog201 is the github.com/evcorehq/ocpp/grpc201/events.Log of the OCPP 2.0.1 Events API on the table event, which Store201 writes. |
| [`NewEventLog201`](https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#NewEventLog201) | NewEventLog201 returns the event log of OCPP 2.0.1 on database for the operator with the id. |
| [`EventLog21`](https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#EventLog21) | EventLog21 is the github.com/evcorehq/ocpp/grpc21/events.Log of the OCPP 2.1 Events API on the table event, which Store21 writes. |
| [`NewEventLog21`](https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#NewEventLog21) | NewEventLog21 returns the event log of OCPP 2.1 on database for the operator with the id. |
| [`Nodes`](https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#Nodes) | Nodes is the link.Nodes store on the table gateway_node. |
| [`NewNodes`](https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#NewNodes) | NewNodes returns the store of the gateway nodes on database. |
| [`Operators`](https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#Operators) | Operators is the operator.Store on the table operator. |
| [`NewOperators`](https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#NewOperators) | NewOperators returns the store of the operators on database. |
| [`Sessions`](https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#Sessions) | Sessions is the ocppcore.SessionStore on the tables station_session and station_message_id. |
| [`NewSessions`](https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#NewSessions) | NewSessions returns the OCPP-J session store on database for the operator with the id. |
| [`Stations`](https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#Stations) | Stations is the registry.Store on the table station. |
| [`NewStations`](https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#NewStations) | NewStations returns the station registry on database for the operator with the id. |
| [`Store16`](https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#Store16) | Store16 is the store port of the OCPP 1.6 engine: the Charge Points on the tables station_state, connector_status and connector_meter_value, and the transactions on the tables transaction and transaction_meter_value. |
| [`NewStore16`](https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#NewStore16) | NewStore16 returns the store of the OCPP 1.6 engine on database for the operator with the id. |
| [`Store201`](https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#Store201) | Store201 is the store port of the OCPP 2.0.1 engine, and the reader of its Data API. |
| [`NewStore201`](https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#NewStore201) | NewStore201 returns the store of the OCPP 2.0.1 engine on database for the operator with the id. |
| [`Store21`](https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#Store21) | Store21 is the store port of the OCPP 2.1 engine, and the reader of its Data API. |
| [`NewStore21`](https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#NewStore21) | NewStore21 returns the store of the OCPP 2.1 engine on database for the operator with the id. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp/postgres).
This package is part of [`ocpp`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Connections]: https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#Connections
[EventLog16]: https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#EventLog16
[EventLog201]: https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#EventLog201
[EventLog21]: https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#EventLog21
[Nodes]: https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#Nodes
[Operators]: https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#Operators
[Sessions]: https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#Sessions
[Stations]: https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#Stations
[Store16]: https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#Store16
[Store201]: https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#Store201
[Store21]: https://pkg.go.dev/github.com/evcorehq/ocpp/postgres#Store21
[link.Nodes]: https://pkg.go.dev/github.com/evcorehq/ocpp/link#Nodes
[link.Routes]: https://pkg.go.dev/github.com/evcorehq/ocpp/link#Routes
[ocppcore.SessionStore]: https://pkg.go.dev/github.com/evcorehq/ocppcore#SessionStore
[operator.Store]: https://pkg.go.dev/github.com/evcorehq/ocpp/operator#Store
[registry.Store]: https://pkg.go.dev/github.com/evcorehq/ocppcore/registry#Store
