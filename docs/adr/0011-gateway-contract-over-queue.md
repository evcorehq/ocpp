# 0011. The gateway contract travels over a queue port

- Status: Accepted
- Date: 2026-12-20
- Changed by: [0043](0043-queue-drivers.md): the queue has
  drivers, and PostgreSQL is not one of them

## Context

D2 (2026-12-19) put the gateway contract on one gRPC stream per gateway node. A
stream binds a gateway node to a core instance, which makes the core stateful
and scaling harder. The maintainer's words, 2026-12-20: "we might need to have a
queue system to comunciate, thats possible".

## Decision

The gateway contract travels over a queue port, keyed by station id (decided
2026-12-20). It supersedes D2.

- PostgreSQL is the default backend, so a small install needs nothing more than
  the database.
- NATS JetStream or Kafka come in through the Queue URL setting.
- The contract keeps its six messages. Only the transport changes.

## Consequences

- Each backend must give one consumer per station at a time. The M1 queue ADR
  fixes how: a lock per station in PostgreSQL, a subject per station in NATS, a
  partition key in Kafka.
- Each backend is an adapter package. A NATS or Kafka client is imported only
  inside its adapter ([ADR 0021](0021-standard-library-first.md)).
- Proposal: a gateway node announces itself with a heartbeat in the queue, and
  when it ends, the core closes that node's sessions. The M1 recovery ADR
  settles it.
