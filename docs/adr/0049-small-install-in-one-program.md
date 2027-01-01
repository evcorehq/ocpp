# 0049. A small install joins the gateway and the core in one program

- Status: Accepted
- Date: 2027-01-01
- Changes: "with no in-process mode" in
  [ADR 0009](0009-gateway-apart-from-core.md)

## Context

[ADR 0009](0009-gateway-apart-from-core.md) makes the gateway and the core two
programs in every install, so that a restart of the core disconnects no station.
The price is a queue server and one more program.

The maintainer set two sizes for EVcore on 2027-01-01:

- a small install on one host, for about 1,000 chargers;
- a large install of clusters, for up to 100,000 chargers.

On one host, the queue server adds a part to install, watch and update. An update
of a small install can disconnect its stations for a short time.

ADR 0009 refused an in-process mode because it would be a second code path. Since
[ADR 0043](0043-queue-drivers.md) it is not: the queue is a port, and its
in-memory driver already serves programs that run both ends in one process.

## Decision

- A small install runs the gateway and the core in one program, with the
  in-memory driver of `ocppqueue`. It needs no Redis or Valkey.
- A large install runs a cluster of gateways and a cluster of cores, joined by
  Redis or Valkey. [ADR 0009](0009-gateway-apart-from-core.md) still describes
  it.
- Both speak the same gateway contract over the same port. No code of the
  gateway or the core asks in which size it runs.
- The program that joins them imports the gateway from `ocppgateway`. The gateway
  stays in its own repository, and it still works alone.
- The end-to-end tests run against both sizes.

Proposal: the program `ocpp` also starts the gateway when `OCPP_QUEUE_URL` is
`memory://`. So no setting is added to
[ADR 0022](0022-closed-settings-list.md) for the choice itself. The settings of
the gateway then belong to this program too.

## Consequences

- A small install has one program and PostgreSQL.
- In a small install, a restart or an update closes every station connection, and
  the stations connect again. The messages in the in-memory queue are lost. Their
  CALLs get no answer, as with any lost connection.
- A small install has exactly one instance. A second one would not see the
  stations of the first.
- An operator who grows changes the setting and starts the gateways. The database
  stays as it is.
- The end-to-end tests take longer, because they run twice.
