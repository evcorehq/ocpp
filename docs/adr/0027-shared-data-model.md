# 0027. One shared data model, owned by the core

- Status: Accepted
- Date: 2026-12-20

## Context

Three version engines and the core share one database, because the database URL
is the only required setting ([ADR 0004](0004-standalone-service.md)). The first
draft of this record kept a separate set of tables per version, first in a
PostgreSQL schema per version and then with a table name prefix per version.

The maintainer rejected both: the engine integrates the OCPP versions. A station
is one station, whatever version it speaks, so there is no `ocpp16_chargers`
next to an `ocpp21_chargers`.

## Decision

- One data model serves every OCPP version. Its tables live in one PostgreSQL
  schema, with plain names and no version prefix, for example `station`.
- This repository, evcorehq/ocpp, owns that model: the tables, the migrations,
  the SQL queries and the PostgreSQL adapters.
- Each version engine keeps its domain store port and its in-memory store. The
  core implements every version's port on the shared tables, and maps the spec
  words, for example Charge Point (1.6) and Charging Station (2.x), to station.
- A version engine keeps no SQL and no PostgreSQL package of its own.
- Data that only some versions have gets a table of its own, shared by those
  versions, for example the device model of OCPP 2.0.1 and 2.1. The table name
  says what the data is, never which version it comes from.

## Consequences

- This amends [ADR 0018](0018-postgresql-and-in-memory-store.md) and
  [ADR 0020](0020-sqlc-and-migrations.md): the PostgreSQL adapters, queries and
  migrations are in this repository, not in each version repository.
- [ADR 0007](0007-ocppcore-session-mechanics.md) still holds: the domain store
  port stays in each version engine, and ocppcore keeps only the session store.
- A version engine used alone runs on its in-memory store. To run on
  PostgreSQL, a project uses this engine or writes its own adapter for the
  port.
- The shared model must stay faithful to every version's spec. A change for one
  version is checked against the others.
- Work for M1: add the shared tables and adapters here, then remove the
  `postgres` packages of ocpp16, ocpp201 and ocpp21.
