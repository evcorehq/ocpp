# 0051. A second address, so one gateway serves ws and wss

- Status: Accepted
- Date: 2027-01-01
- Changes: the list of [ADR 0022](0022-closed-settings-list.md)

## Context

A gateway has one address for the stations, with or without TLS. An operator
with stations on security profile 1, without TLS, and others on profile 2 or 3
runs two gateways on the same queue.

[ADR 0049](0049-small-install-in-one-program.md) makes a small install one
program, with one gateway and a queue that no other program can reach. So a small
install could not serve both groups of stations.

The spec has the answer. A Central System with stations on different security
profiles may use a different port for each group (A00.FR.006 of the OCPP 1.6
Security Whitepaper, and of OCPP 2.0.1 and 2.1). The
core checks each connection against the profile of its station (A00.FR.002).

## Decision

Proposal: one more setting of the gateway, `OCPP_STATION_TLS_LISTEN_ADDRESS`.

- When it is empty, nothing changes: `OCPP_STATION_LISTEN_ADDRESS` is the only
  address, and the TLS certificate turns on wss there.
- When it has a value, the stations at this address use wss, and the stations at
  `OCPP_STATION_LISTEN_ADDRESS` use ws. It needs the TLS certificate and its key.

Each connection tells the core whether it has TLS, as before. So a station on
profile 2 or 3 that comes to the address without TLS is still refused.

Rejected: a list of addresses in the setting that exists. Each address would need
a mark for TLS, and every install would have to learn it.

## Consequences

- A small install serves ws and wss. A large one needs no second group of
  gateways for that.
- The closed list of ADR 0022 gains one row. It changes infrastructure only,
  never protocol behaviour.
- An operator whose stations all use TLS leaves the setting empty. Then no
  address takes a connection without TLS.
