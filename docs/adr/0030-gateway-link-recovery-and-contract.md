# 0030. The gateway link: contract, queue and recovery

- Status: Proposal
- Date: 2026-12-21
- Changed by: [0043](0043-queue-drivers.md): it changes
  the heartbeats of section 5 and the queue semantics of section 7

## Context

The gateway and the core are two programs
([ADR 0009](0009-gateway-apart-from-core.md)). They speak the gateway contract
over a queue port keyed by station id
([ADR 0011](0011-gateway-contract-over-queue.md)). The core holds no state in
memory ([ADR 0012](0012-stateless-core.md)). The gateway moves raw text only
([ADR 0010](0010-pure-go-core-replaceable-transport.md)), through ocppj-ws,
which is transport only ([ADR 0008](0008-ocppj-ws-transport-only.md)).

M0 left these points open:

- The eight Proposals of the contract in evcorehq/ocppapi#2.
- What the link does when the core, the queue or the gateway goes away, and
  when a station connects while the core is away.
- The node heartbeat that [ADR 0011](0011-gateway-contract-over-queue.md)
  proposed.
- What the queue backends must guarantee, and where the queue port lives.
- How the gateway drains on stop. In M0 its Shutdown does not close the
  WebSocket connections, because the HTTP server has handed them over.
- How each contract field maps to the ocppj-ws API.

Facts this record builds on:

- OCPP 1.6 sets no message timeout. Errata v4.0 item 3.82 adds the optional
  key MessageTimeout, in seconds, with no default. OCPP-J 1.6 section 4.1.1
  leaves the timeout to the implementation.
- EVerest libocpp, the reference after the spec, uses for 1.6: a message
  timeout of 30 seconds, 3 attempts for a transaction message with 30 seconds
  between them, and a reconnect back-off from 3 seconds with up to 10 seconds of
  random spread (`message_queue.hpp`, `profile_schemas/Internal.json`).
- A 1.6 station that loses its connection works offline: it authorizes
  locally where allowed and queues its transaction messages (OCPP 1.6 sections
  3.5 and 3.7). A station that keeps its socket but gets no answers does not.
- OCPP-J 1.6 section 3.2: a station the CSMS does not know gets HTTP 404. When
  the CSMS agrees to none of the offered subprotocols, it completes the
  handshake without a Sec-WebSocket-Protocol header and closes at once.
  Errata v1.0 item 3.3: after a refusal the station retries with back-off.
- OCPP-J 1.6 section 5.4: a station that reconnects sends no BootNotification
  unless its boot data changed.

## Decision

### 1. The contract (evcorehq/ocppapi)

The eight Proposals of ocppapi#2 are accepted, with two changes.

| #   | Proposal of ocppapi#2                                                    | Decision                                                                         |
| --- | ------------------------------------------------------------------------ | -------------------------------------------------------------------------------- |
| 1   | Proto package `ocppapi.gateway.v1`, Go path without `/v1`                | Accepted                                                                         |
| 2   | `connection_id` in both envelopes                                        | Accepted. Its format is fixed: see below                                         |
| 3   | `gateway_id` in Connect                                                  | Changed: it moves to both envelopes. The Connect field is deprecated             |
| 4   | `bytes` for Frame and Send data                                          | Accepted                                                                         |
| 5   | Accepted{subprotocol} or Refused{http_status}; empty subprotocol + Close | Changed: an empty subprotocol alone tells the gateway to close; no Close follows |
| 6   | The Connect facts                                                        | Accepted                                                                         |
| 7   | Layout `<version>/<api>`, `admin`                                        | Accepted                                                                         |
| 8   | Generated code at the import path                                        | Accepted                                                                         |

Reasons for the two changes:

- `gateway_id` in both envelopes. The core needs the node to route every
  CoreMessage, and the queue backend routes on it. With it in every
  GatewayMessage, and the agreed subprotocol with it (below), the core can
  rebuild a session from any message after it lost its session state. So no
  re-announcement step is needed (section 4). The Connect field stays, marked
  deprecated, because buf breaking forbids removing it. The gateway leaves it
  empty.
- No Close after an empty subprotocol. ocppj-ws already completes the
  handshake without the header and closes at once with 1002 Protocol Error
  (RFC 6455 section 7.4.1). A Close from the core would arrive after the socket
  is gone. The gateway sends Closed itself.

New contract fields and messages:

| Where          | Field or message                | Meaning                                                                                                                                                                                                   |
| -------------- | ------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| GatewayMessage | `gateway_id` (6)                | The node that sent it and holds the socket                                                                                                                                                                |
| GatewayMessage | `subprotocol` (7)               | The agreed subprotocol, for example `ocpp1.6`. Empty on Connect, on the Closed after Accepted with an empty subprotocol (1002), and on the Closed after a Connect that got no ConnectResult in time (503) |
| Frame          | `received_at` (2)               | When the gateway read the frame from the socket (section 6a)                                                                                                                                              |
| CoreMessage    | `gateway_id` (6)                | The node that must take it. The queue routes on it                                                                                                                                                        |
| NodeHeartbeat  | `gateway_id` (1), `boot_id` (2) | A gateway node is alive (section 5)                                                                                                                                                                       |
| ids            | `connection_id`, `boot_id`      | A UUID version 7 (RFC 9562) in its text form, made by the gateway node. Only ids of one node compare by time (section 5). Between nodes, the station's queue order decides (section 4)                    |

### 2. Recovery while the core is away

Decided by the maintainer on 2026-12-24: the gateway keeps the sockets,
buffers the frames and replays them.

While the core is away, the gateway keeps every station socket open. It still
answers the station's pings, so the station sees a healthy link. It keeps
taking the station's frames, in order:

- When the queue works, the frames go into the queue as usual. The queue is the
  buffer. The core takes them in order when it is back. There is no separate
  replay step.
- When the queue does not work, the gateway holds the frames in memory, per
  station, in order, and publishes them in order before any newer frame when
  the queue works again.

The gateway closes a station's socket with 1011 Internal Error and the reason
"core unavailable" when either limit is reached, and then sends Closed:

| Limit                                                        | Default    | Why                                                                                                                                                                                      |
| ------------------------------------------------------------ | ---------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Age of the station's oldest frame that no core has taken yet | 30 seconds | At that age the station's own CALL has timed out (EVerest: 30 seconds). From then on the station is better off offline, where the spec gives it local authorization and a message queue. |
| Bytes of those frames                                        | 2 MiB      | Two frames of the 1 MiB ocppj-ws read limit. Each frame counts 512 bytes more than its size, so small frames cannot fill the memory of the gateway.                                      |

The number of frames has no limit. A 2.1 station sends SEND messages while its
CALL waits, as many as it wants (OCPP-J 2.1, section 4.2.4).

The station then reconnects with its own back-off, as OCPP-J says. A core
restart takes seconds, well inside 30 seconds, so a restart disconnects no
station. These values are fixed, not settings
([ADR 0022](0022-closed-settings-list.md)).

1011 and not 1001: RFC 6455 section 7.4.1 gives 1001 Going Away to an endpoint
that goes away, which is the shutdown case (section 8). Here the gateway stays
and cannot serve the request, which is 1011.

### 3. The four cases

| Case                                      | Expected behaviour                                                                                                                                                                                                                                                                                                                                   | Test that proves it (evcorehq/ocpp-gateway, functional with the in-memory queue and integration with PostgreSQL)                                                 |
| ----------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| The core restarts                         | The socket stays open. Frames wait in the queue. The new core takes them in order and answers. With a session store in PostgreSQL nothing else happens. With the in-memory store the core rebuilds the link from the envelope and serves the station without a boot record (section 4).                                                              | `TestRecovery_coreRestartKeepsSocket`: M1 done-when 2. The socket stays open, and a Heartbeat sent while the core is away gets its CALLRESULT after the restart. |
| The queue drops                           | The socket stays open. Frames wait in memory, in order, and are published in order when the queue is back. The limits of section 2 apply. A node that cannot write its heartbeat for 20 seconds closes all its sockets with 1011, before the core closes its links at 30 seconds (section 5).                                                        | `TestRecovery_queueDropKeepsOrder` and `TestRecovery_queueDropPastLimitCloses`                                                                                   |
| The gateway restarts                      | Its sockets are lost and the stations reconnect. The node starts with a new `boot_id`. When the core sees it, it closes every session of that node whose `connection_id` is older than the `boot_id`. If the node does not come back, its heartbeat ends and the core closes all its sessions after 30 seconds.                                      | `TestRecovery_gatewayRestartDropsSessions` (the core side of this test runs in evcorehq/ocpp)                                                                    |
| A station connects while the core is away | The gateway publishes Connect and waits up to 10 seconds for ConnectResult. Then it refuses the upgrade with 503 Service Unavailable and publishes Closed (1006, "connect timed out") for that `connection_id`, so a late ConnectResult finds nothing and the core ends the session it opened. When the queue does not work, it answers 503 at once. | `TestRecovery_connectWhileCoreAwayRefuses`                                                                                                                       |

10 seconds for ConnectResult: the core decides on a Connect from its store in
milliseconds, and the station's own timeouts are around 30 seconds. 503 is the
HTTP status for a server that cannot serve for now (RFC 9110 section 15.6.4).
The station retries with back-off, as errata v1.0 item 3.3 asks after a
refusal.

Each engine test names the spec section it checks. The frames in these tests
are the examples of the OCPP-J spec, sent by a plain WebSocket client: no
station model.

### 4. Re-announcing sessions

No new message and no Connect flag. Every GatewayMessage carries
`station_id`, `connection_id`, `gateway_id` and `subprotocol`. That is all the
state the link needs.

The core keeps one link record per station: the current `connection_id`, the
gateway node, the subprotocol, and whether the link is open or closed. It
lives in the session store: PostgreSQL in the engine
([ADR 0012](0012-stateless-core.md)), memory in M1. The rules:

- **The newest connection** is the one of the latest Connect in the station's
  queue order (section 7), never the larger UUID. Two nodes' clocks can differ,
  and a reconnect can land on another node. A Connect replaces the record and
  closes the old connection ([ADR 0013](0013-duplicate-connection-newest-wins.md)).
- **A late Connect changes nothing.** The gateway refuses an upgrade after 10
  seconds. So a Connect whose `connection_id` is 20 seconds old or more has no
  socket. When the station has another open connection, the core drops such a
  Connect and logs a warning, because the clock of the gateway can be wrong too.
  Without one, it handles it as any other.
- **A new security profile counts once the station has the connection.** Until
  then the station can go back to its old profile (Security Whitepaper,
  A05.FR.08). So the core first stores the new profile with the connection. It
  settles the profile as the last step of the Connect, after its answer is on
  the queue. From then on the core refuses the old profile (A05.FR.09). A
  Connect that fails halfway settles nothing. Neither does one of 5 seconds or
  older: after 10 seconds its gateway has refused it with 503, and the clock of
  the core can be behind. There, the first frame settles the profile. A Connect
  without a subprotocol that the core serves never does, because its socket
  closes at once.
- **A refused Connect leaves no open connection.** The gateway sends no Closed
  after a refusal. So the core ends the connection when an earlier delivery of
  the same Connect opened it.
- **A message for another connection is dropped**: a late frame of an old
  connection, a frame after the core closed the link (newest wins, a gone
  node, a restarted node), and a frame after the Closed that follows a 503.
- **Rebuild only without a record.** When the core has no record for the
  station at all, it takes the link from the envelope of the first message.
  That happens only when the record is lost, which the in-memory store does on
  a core restart. A deletion removes the record too. So a station that never
  connected takes no link this way: the message is of a deleted station with
  the same identity, and its socket gets a Close.

The in-memory core cannot know a connection it closed before its restart. That
is acceptable: the gateway closed that socket when the Close reached it, so
only frames queued before then can arrive, and the Closed that follows them in
queue order ends the rebuilt link.

A core without a boot record for the station, after a restart with the
in-memory store, serves its messages as from a station that is booted and
accepted (Proposal). The station does not boot again on its own: it kept its
socket, and even after a reconnect it sends no BootNotification unless its
boot data changed (OCPP-J 1.6 section 5.4). Open transactions are lost with the
store: the version engine answers a StopTransaction or MeterValues of a
transaction it does not know as it would answer any unknown transaction. M1
compares this with CitrineOS v2.1.0, and a difference goes to
`discrepancies.md` in ocpp-conformance.

This replaces the re-announcement step of the plan. A re-announcement would
reach the core after the frames the queue already holds for that station, so
the core would take those frames without a session. Facts in every message
avoid that ordering problem.

The security facts of Connect (TLS state, certificates, Authorization header)
are not repeated. The core needs them only to accept the connection, which
happened before.

### 5. Node liveness

- Every gateway node writes a NodeHeartbeat every 10 seconds: its
  `gateway_id` and its `boot_id`, a UUID version 7 made when the node starts.
  It has no station id, so it does not travel in the per-station stream: the
  backend keeps it apart, in its own table (PostgreSQL) or subject (NATS).
- Every core instance checks the heartbeats. Two checks at once are safe
  ([ADR 0043](0043-queue-drivers.md)).
- A node with no heartbeat for 30 seconds is gone. The core closes all its
  links as if a Closed (1006) had arrived for each. A command to one of
  those stations then fails at once.
- A heartbeat with a new `boot_id` means the node restarted. The core closes
  every link of that node whose `connection_id` is older than the
  `boot_id`. Both ids come from the node's own clock, so the comparison needs
  no shared clock.
- A node that cannot write its heartbeat for 20 seconds closes all its sockets
  with 1011 (section 3, the queue drops). 20 is below the core's 30, so the
  sockets are gone before the core closes their links, and no frame of a
  closed link can follow.
- While the queue is away, the core checks no node, and afterwards it waits 30
  seconds for the heartbeats. By then a healthy node beats again with the same
  `boot_id`. So the core cannot see which sockets ended during the outage. The
  gateway keeps Closed for each of them until the queue takes it. It drops only
  their frames after 30 seconds, and the Closed of a Connect that the queue did
  not take.
- When a node starts, the backend drops the CoreMessages left for it from an
  earlier boot.

Three missed heartbeats make 30 seconds on the core side: the same scale as the station's
timeout, and one small write per node every 10 seconds.

### 6. A CALL in flight when the core goes away

The gateway sends no CALLERROR. It moves raw text only and does not know that
a frame is a CALL. The station's CALL waits in the queue. When the core is back
within 30 seconds, it answers. The station may have timed the CALL out already.
Then it ignores the late CALLRESULT and retries a transaction message
(OCPP 1.6 section 3.7.1). EVerest resends a transaction message with the same
message id. The core applies a repeated CALL once. What it answers depends on
the version:

- OCPP 2.0.1 and 2.1: a CALL sent again has the same message id (Part 4, section
  4.1.4), so the core sends the stored answer again: the same CALLRESULT or
  CALLERROR.
- OCPP 1.6: a message id must differ from every id that the sender used before
  on the same connection (OCPP-J 1.6 section 4.1.4). The core drops the copy.
  The answer to the first one is on its way already.

A CALL from the core that is in flight when the core goes away: the station's
CALLRESULT waits in the queue. A core with its session state in PostgreSQL
matches it. A core with the in-memory store has lost the pending CALL and
drops the answer. The caller of the Command API has already seen the restart as
an error.

### 6a. The time of receipt

Frame carries `received_at`: the time the gateway read the frame from the
socket, as a `google.protobuf.Timestamp` from the gateway node's clock. The
core uses it wherever it needs the time a station's message arrived, never
the time it took the message from the queue. Two places need it in 1.6:

- A StatusNotification without `timestamp`: "If absent time of receipt of the
  message will be assumed" (OCPP 1.6 section 6.47).
- The receive time of every event the core publishes on the Events API.

Without it, a frame that waited in the queue during a core restart (section 2)
would get the time of the replay, up to 30 seconds late. The gateway node's
clock must be kept in sync (NTP), like any server clock. A Frame without
`received_at` (zero) is a contract violation; the core then uses the time it
takes the frame and the gap is logged.

### 7. Queue semantics

Every backend gives:

- **Order per station.** The messages of one station arrive in the order they
  were published, in each direction.
- **One consumer per station at a time** on the core side. A core instance
  holds the station's lock while it handles a message. The Command API path
  takes the same lock, so a CSMS CALL never overtakes a CALLRESULT. CoreMessages
  go only to the node named by `gateway_id`.
- **A pause between retries.** When the handling of a message fails, the core
  waits before it gives the message back: 50 milliseconds, then twice as long
  after each failure in a row, up to 5 seconds.
- **The core waits for the queue.** When the queue server is away, the core goes
  on and tries again each second, also when the server answers with a fault. It
  does not end, because a restart would not help.
- **At least once.** A message is removed only after its consumer
  acknowledges it, after handling. When a consumer dies first, the message is
  delivered again, to the next holder of the lock.
- **Dedupe.** Each message has an id that grows per station. A consumer skips
  a message it has already applied. The core also dedupes OCPP frames by
  message id ([ADR 0012](0012-stateless-core.md)). The gateway skips a Send it
  has already written.
- **Backlog per station.** The gateway can ask how many of its frames per
  station no core has taken yet, and the age of the oldest. Section 2 needs it.
- **Node heartbeats** as in section 5.

How each backend does it:

| Backend                  | One consumer per station                               | Order and dedupe                     |
| ------------------------ | ------------------------------------------------------ | ------------------------------------ |
| PostgreSQL (default, M1) | An advisory lock on the station key, lower(station id) | A sequence per row; oldest row first |
| NATS JetStream (later)   | A subject per station                                  | Stream sequence                      |
| Kafka (later)            | Station id as the partition key                        | Offset per partition                 |

The PostgreSQL backend pull request says whether the lock is held per session
or per transaction, and why: a transaction held open while the core waits for
the Decider is the cost to weigh. Other details for PostgreSQL also belong to
that pull request: wake-up by LISTEN/NOTIFY or polling, and table names under
[ADR 0027](0027-shared-data-model.md).

Where it lives (Proposal): the port in package `queue`, an in-memory backend in
`queue/memory` and the PostgreSQL backend in `queue/postgres`, all in
evcorehq/ocpp-gateway. The core imports these three packages and nothing else
of the gateway, and never ocppj-ws. This is an exception to the rule that the
core imports no part of the gateway ([design](../design.md#pieces)): the port
is shared by both programs, and it has no better home today. The other home is
a repository of its own, evcorehq/ocpp-queue, which only the maintainer can
create.

### 8. Shutdown

On stop, the gateway:

1. stops taking new connections;
2. closes each socket with 1001 Going Away and the reason "gateway shutting
   down";
3. publishes Closed (1001) for each;
4. stops its heartbeat and exits.

The gateway closes all sockets at the same time. A write to a station has a
limit of 30 seconds, so a station that reads nothing does not hold the others.

The whole stop has a bound of 10 seconds: 6 for the drain, 2 for the close of
the queue and 1.5 for the last telemetry. ocppj-ws waits up to 5 seconds for the
station's close frame. The stations spread their reconnects with their own
random back-off. Closing a few sockets at a time, for scale-down under load,
comes with M8. ocppj-ws gives the call that closes every open connection and
waits for its ServeFunc to return.

### 9. Contract to ocppj-ws

| Contract                       | ocppj-ws                                                                                                                                                                                                                                |
| ------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `station_id`                   | `Handshake.Identity`, then `Conn.Identity()`                                                                                                                                                                                            |
| `connection_id`                | Made by the gateway in its AcceptFunc, before it publishes Connect                                                                                                                                                                      |
| Connect.subprotocols           | `Handshake.Subprotocols`                                                                                                                                                                                                                |
| Connect.tls                    | `Handshake.TLS != nil`                                                                                                                                                                                                                  |
| Connect.client_certificates    | `Handshake.TLS.PeerCertificates`, each `.Raw`, the leaf first                                                                                                                                                                           |
| Connect.authorization          | `Handshake.Authorization`                                                                                                                                                                                                               |
| ConnectResult Accepted{p}      | AcceptFunc returns p and nil                                                                                                                                                                                                            |
| ConnectResult Accepted{""}     | AcceptFunc returns "" and nil. ocppj-ws closes with 1002 and does not call ServeFunc, so the gateway publishes Closed (1002, "no agreed subprotocol") itself                                                                            |
| ConnectResult Refused{s}       | AcceptFunc returns `&RefusalError{StatusCode: s}`. For 401, ocppj-ws adds `WWW-Authenticate: Basic realm="OCPP", charset="UTF-8"`; the realm "OCPP" stays a Proposal                                                                    |
| No ConnectResult in 10 seconds | AcceptFunc returns `&RefusalError{StatusCode: 503}`                                                                                                                                                                                     |
| Frame.received_at              | The gateway's clock when `Conn.Read` returns                                                                                                                                                                                            |
| Frame.data                     | `Conn.Read` in ServeFunc                                                                                                                                                                                                                |
| Send.data                      | `Conn.Write`                                                                                                                                                                                                                            |
| Close{code, reason}            | `Conn.Close(code, reason)`                                                                                                                                                                                                              |
| Closed{code, reason}           | The `*CloseError` that `Conn.Read` wraps. 1006 when the connection dropped. A binary frame: `ErrBinaryMessage`, the socket is closed with 1003, Closed carries 1003. A frame over the read limit: closed with 1009, Closed carries 1009 |
| Shutdown drain                 | The ocppj-ws drain call (section 8)                                                                                                                                                                                                     |

## Consequences

- Tracks 3 and 4 build against a fixed shape: the contract fields above, the
  queue semantics and the four tests.
- A core restart disconnects no station, as long as it takes less than
  30 seconds. M1 checks it with `TestRecovery_coreRestartKeepsSocket`.
- The contract only grows. Connect.gateway_id stays as a deprecated field.
- The gateway gains state it must bound: frames in memory while the queue is
  down. The limits of section 2 bound it.
- The 30-second limit follows the most common station timeout. A station with
  a longer MessageTimeout is closed before it would have given up. This is a
  fixed value; changing it needs a new record.
- The recovery part, and the home of the queue packages, wait for the
  maintainer. When he changes them, this record changes first.
