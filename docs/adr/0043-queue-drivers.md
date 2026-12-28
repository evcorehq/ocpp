# 0043. The queue is a small port with drivers

- Status: Accepted. The points marked "Proposal" are open
- Date: 2026-12-28

## Context

The gateway and the core talk over a queue port
([ADR 0011](0011-gateway-contract-over-queue.md)). Its default backend is
PostgreSQL, so the gateway needs a database, although it stores nothing. Only
this repository may open a database
([ADR 0042](0042-spec-rules-in-ocppcore.md)).

Teams already run a queue server: Redis, Valkey, NATS or RabbitMQ. They want to
use that one. Today's port asks for more than a queue: a lock for each station, a
list of the gateway nodes, and the number of messages that wait for a station.
RabbitMQ has none of the three, and Redis has them only outside its streams.

## Decision

The queue is a port in a repository of its own,
[ocppqueue](https://github.com/evcorehq/ocppqueue), with one driver for each
queue server. The gateway needs no database. PostgreSQL is no longer a queue.

- The first driver is for Redis and Valkey, which speak the same protocol. NATS
  and RabbitMQ can follow.
- The scheme of `OCPP_QUEUE_URL` selects the driver, for example `redis://` or
  `rediss://`. Both programs now need the setting. No other setting is added.
- An in-memory driver serves tests, and programs that run both ends in one
  process.

### 1. What a driver does

A message has a key and a body. It goes to a named destination: `core`, which all
core instances read together, or the name of one process, which only that process
reads. The four operations:

| Operation | Meaning |
| --- | --- |
| Publish | Put a message on a destination. It returns when the server has stored it |
| Receive | Take the next message of a destination |
| Ack | The work is done: remove the message |
| Release | Give the message back: it comes again before any later one with its key |

Every driver guarantees the same rules, and the test suite in ocppqueue checks
them:

- **Order for each key.** Messages with one key arrive in the order in which
  their Publish calls returned.
- **One at a time for each key.** A message does not arrive while an earlier one
  with the same key is still in work.
- **At least once.** When a receiver dies before Ack, another one gets the
  message. A repeated message has the same id, so a receiver can skip it.

A receiver that hangs can lose its place while it still works. Another one then
gets the same message. So a save of a session must fail when another instance
saved it in between. The store of the core checks that, not the driver.

The key of a station is its operator and its identity in lower case, as in
[ADR 0040](0040-operators.md). The driver does not know what a key means.

A driver may drop a message that waited for more than one hour (Proposal). A
station whose CALL got no answer sends its transaction messages again (OCPP 1.6
section 3.7.1, OCPP 2.0.1 and 2.1 E13), and the gateway closes the socket after
30 seconds, so nothing useful is that old.

### 2. The three extra jobs move to the programs

**The lock of a station.** A command of the CSMS must not overtake the answer to
a CALL that the core still handles. Until now the core locked the station. Now
everything that changes a station travels through the station's own queue, and
the rule "one at a time for each key" keeps the order:

- The Command API publishes the CALL to `core` with the key of the station
  (`Command`). The instance that takes it sends the CALL, or keeps it until the
  CALL before it has its answer.
- The answer goes to the instance that waits (`CommandResult`), at the
  destination that the `Command` names. So a command also works when another
  instance than the one that got the request holds the station. Today it gets no
  answer then.
- A `Command` has an end time. The core does not send a CALL after it. A caller
  that stops earlier publishes `CancelCommand`.
- The removal of a station, and the end of the connections of a gone gateway
  node, are messages with the key of the station too.

**The list of gateway nodes.** A node publishes its `NodeHeartbeat` to `core`, with
the node as the key. The core keeps the last one of each node in its own store.
The limits of [ADR 0030](0030-gateway-link-recovery-and-contract.md) section 5
stay: a beat every 10 seconds, a node is gone after 30, and it closes its sockets
after 20 without a queue. Each instance may check the nodes. Two checks give the
same `Closed` messages, and the second one changes nothing.

**The messages that wait for a station.** The gateway numbers the frames of each
socket. The core confirms each frame that it handled, with its number
(`FrameHandled`), before the Ack. The gateway counts the frames without a
confirmation, their size and the age of the oldest one. The limits of ADR 0030
section 2 stay: 30 seconds, 16 frames, 2 MiB.

### 3. A node that starts again

The destination of a process has the id of its start (`boot_id`), not only the
name of the node. A process that starts again reads a new destination, so it never
sees a message for a socket that is gone. The driver deletes a destination that
nobody read for one hour (Proposal).

### 4. How the Redis driver does it

Proposal, to be settled in ocppqueue:

- `core` is a fixed number of streams. The hash of the key selects the stream, so
  the messages of a key stay in order.
- One receiver reads a stream at a time. It holds a lease that it renews. When it
  dies, the lease ends and another instance takes the stream, with the messages
  that had no Ack.
- One slow station would hold the others of its stream. So the receiver of a
  stream works on several keys at once, and on one message for each key.
- The server must keep its data on disk (`appendonly yes`). Without it, a restart
  of the server loses the messages that wait. The stations then send their
  transaction messages again.

## Consequences

- The gateway runs without a database, and any queue server with a driver works.
- A small install needs one more server than before, next to PostgreSQL. The
  compose files and the Linux package say how to run it.
- The core sends one more small message for each frame.
- A command passes the queue once before it goes to the station.
- An upgrade stops the gateway and the core, and starts both with the new version.
  Messages in the old queue tables are lost, and the stations connect again.
- This record changes [ADR 0011](0011-gateway-contract-over-queue.md) (PostgreSQL
  is no longer the default queue),
  [ADR 0018](0018-postgresql-and-in-memory-store.md) (the database is only the
  store), [ADR 0022](0022-closed-settings-list.md) (the gateway needs no database
  URL, and both programs need the queue URL) and sections 5 and 7 of ADR 0030.
- Until the gateway and the core use ocppqueue, the code follows the older
  records.
