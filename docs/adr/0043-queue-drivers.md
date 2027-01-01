# 0043. The queue is a small port with drivers

- Status: Accepted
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
- The scheme of `OCPP_QUEUE_URL` selects the driver: `redis://`, `rediss://` for
  TLS, or `unix://` for a Unix socket. Both programs now need the setting. No
  other setting is added.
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

- **Order for each key.** Messages with one key arrive in the order in which the
  server stored them. So a message whose Publish call returned before another
  Publish call started arrives first.
- **One at a time for each key.** A message does not arrive before the earlier one
  with the same key has its Ack. Only a receiver that lost its place can still
  work on an earlier message, as described below.
- **At least once.** When a receiver dies before Ack, another one gets the
  message. A repeated message has the same id, so a receiver can skip it.

A receiver that hangs can lose its place while it still works. Another one then
gets the same message. So a save of a session must fail when another instance
saved it in between. The store of the core checks that, not the driver. The same
goes for a save of what the station reported: it counts only while the session
is the one that the instance loaded. An instance that hangs before it loads the
session finds none, or the one of a newer connection. So a frame never starts a
session: only `Open` does, and the program calls it after it checked that the
connection is open. An instance marks a connection as ending before it ends the
session, and closes the connection after it. The program reads the mark again
after `Open`, also that of a new connection, and ends the session that came too
late. When that fails, the driver delivers the message again. The program then
finds the connection closed, and ends the session at that moment.

Two cases have no record of the connection, so there is no mark to read. A frame
of a connection that the store does not know opens the session first and records
the connection after it. And when a station was removed, nothing is saved for it
any more. If the end of a late session fails in the same moment, that session
stays until a station with the same identity connects.

Work outside the store, such as a frame to a station, can happen twice.

The key of a station is its operator and its identity in lower case, as in
[ADR 0040](0040-operators.md). The driver does not know what a key means.

A driver may drop the messages of a destination that nobody used for one hour. A
station whose CALL got no answer sends its transaction messages again (OCPP 1.6
section 3.7.1, OCPP 2.0.1 and 2.1 E13), and the gateway closes the socket after
30 seconds, so nothing useful is that old.

### 2. The three extra jobs move to the programs

**The lock of a station.** A command of the CSMS must not overtake the answer to
a CALL that the core still handles. Until now the core locked the station. Now
everything that changes a station travels through the station's own queue, and
the rule "one at a time for each key" keeps the order:

- The Command API publishes the CALL to `core` with the key of the station. The
  instance that takes it sends the CALL, or keeps it in the session until the CALL
  before it has its answer.
- The session keeps the address of the caller with the CALL. So any instance can
  take the answer of the station and send it to the caller, and a command also
  works when another instance than the one that got the request holds the station.
  Until now it got no answer then.
- A command has an end time. The core does not send a CALL after it. A caller that
  stops earlier takes its command back with one more message.
- The removal of a station is a message with the key of the station too.

These messages go from one core instance to another, so they are no part of the
gateway contract. `CoreInput.core_message` carries them as bytes that only the core
reads.

**The list of gateway nodes.** A node publishes its `NodeHeartbeat` to `core`, with
the node as the key. The core keeps the last one of each node in its own store.
The limits of [ADR 0030](0030-gateway-link-recovery-and-contract.md) section 5
stay: a beat every 10 seconds, a node is gone after 30, and it closes its sockets
after 20 without a queue. Each instance checks the nodes, and ends the connections
of a gone node itself. Two checks at once are safe: the store refuses the save of
a session that another instance saved in between, and the second check finds
nothing left to end.

**The messages that wait for a station.** The gateway numbers the frames of each
socket. The core confirms each frame that it handled, with its number
(`FrameHandled`), before the Ack. The gateway counts the frames without a
confirmation, their size and the age of the oldest one. The limits of ADR 0030
section 2 stay: 30 seconds and 2 MiB.

### 3. A node that starts again

The destination of a process has the id of its start (`boot_id`), not only the
name of the node. A process that starts again reads a new destination, so it never
sees a message for a socket that is gone. The driver deletes a destination that
nobody used for one hour.

### 4. How the Redis driver does it

- The messages of a destination stand in one sorted set, by key and then by number.
  A list has the keys that are ready for a receiver, and a key is in it once. So
  the order of a station is the order of its numbers, and a slow station holds no
  other station.
- A receiver takes a key with its oldest message and gets a lease of 15 seconds,
  which it renews while it works. When the receiver dies, the lease ends and
  another one gets the same message.
- Lua scripts do each step, so the server runs a step whole or not at all.
- Redis streams were the first idea. A stream gives its messages to several
  receivers without an order for each key, so it needs a fixed number of streams,
  and one slow station then holds the others of its stream.
- The server must keep its data on disk (`appendonly yes`). Without it, a restart
  of the server loses the messages that wait. The stations then send their
  transaction messages again. It also must not delete messages when its memory is
  full (`maxmemory-policy noeviction`).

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
