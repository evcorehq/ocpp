# Changelog

All notable changes to this project are listed in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
with the section names of Conventional Changelog. The project follows
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### ⚠ BREAKING CHANGES

- The Linux package `ocpp` is now `evcore-ocpp`. It takes the place of `ocpp`, and
  keeps the settings, the data and the names of the services. It starts the
  engine, also one that was stopped. Do not purge the old package after that: its
  purge deletes `/etc/ocpp` (ADR 0053).
- `sudo ocpp-ctl reconfigure` takes the place of `sudo ocpp-setup` (ADR 0053).
- A new install of the package is a small install: the service `ocpp` has
  the connections of the stations, and a restart makes them connect again. Set
  `OCPP_QUEUE_URL` in `/etc/ocpp/ocpp.env` for the services `ocpp-gateway` and
  `ocpp-queue`. An upgrade keeps the settings, and so the services (ADR 0049).
- The generated package `postgres/gen` has other queries for the end of a
  station: `SetTransactionMeterValue` is gone, and the parameters of
  `ListTransactionEvents`, `SetTransactionEvents` and `SetTransactionMessages`
  changed. Programs that use the package `postgres` change nothing.
  ([#113](https://github.com/evcorehq/ocpp/pull/113))
- The core refuses a station of OCPP 2.0.1 or 2.1 on security profile 0 with HTTP
  401: the spec does not consider it a valid implementation. Give the station
  profile 1, 2 or 3, or set `OCPP_ALLOW_SECURITY_PROFILE_0=true` in a lab. OCPP
  1.6 does not change (ADR 0047).
  ([#119](https://github.com/evcorehq/ocpp/pull/119))
- `link.Conn` has the new field `PendingProfile`. A store that implements
  `link.Routes` must keep it, and has the new method `Settle`. A migration adds
  it to the table `station_connection`.
  ([#126](https://github.com/evcorehq/ocpp/issues/126))
- `link.Link` has the new field `Ending`, and `link.Routes` has the new method
  `End`, which sets it. A migration adds it to the table `station_connection`.
  ([#154](https://github.com/evcorehq/ocpp/issues/154))
- `session.Runner.Frame` no longer starts a session. Without one of its
  connection, a valid message changes nothing, and `Frame` returns
  `ocppcore.ErrNoSession`. So call `Open` before the first `Frame`.
  ([#151](https://github.com/evcorehq/ocpp/pull/151))
- `link.Engine` has the new method `AllowsProfile`.
  ([#119](https://github.com/evcorehq/ocpp/pull/119))
- The Command API refuses a new password with FailedPrecondition when the station
  has not answered the last 4. The station can have stored any of them, so the
  core keeps them all (A01.FR.03). They end when the station connects with one
  of them, when it accepts one, and with SetAuthorizationKey.
  ([#118](https://github.com/evcorehq/ocpp/pull/118))

### Features

- PostgreSQL 16 or later works, not only 19. So the PostgreSQL of Debian 13,
  Ubuntu 24.04 and Enterprise Linux 9 is enough for the packages.
- `OCPP_QUEUE_URL=memory://` runs the gateway and the core in the program `ocpp`.
  A small install needs PostgreSQL and no Redis or Valkey (ADR 0049).
- One install of the Linux package gives a running engine: `apt install
  ./evcore-ocpp.deb` brings PostgreSQL, creates the database and starts the
  engine. On a host with PostgreSQL, `dpkg -i evcore-ocpp.deb` does too (ADR 0052).
- `sudo ocpp-ctl reconfigure` applies `/etc/ocpp/ocpp.env` after each change, and
  starts or stops the services for the size of the install. `ocpp-ctl` also has
  `status`, `start`, `stop`, `restart` and `tail` (ADR 0053).
- `OCPP_STATION_TLS_LISTEN_ADDRESS` is a second address of the gateway, for wss.
  The stations without TLS keep the first one (ADR 0051).
- The Linux package `evcore-ocpp-server` makes PostgreSQL a hard dependency of
  the engine (ADR 0046).

### Bug Fixes

- A pending station of OCPP 2.0.1 or 2.1 no longer costs more with each
  TransactionEventRequest that a trigger asked for. With 64 triggers for the
  events of 4 transactions, one message cost 350 ms and the station 395 KB in
  the database. Now it costs less than 2 ms and 17 KB. A station that sends
  only what the CSMS asked for gets the same answers.
  ([ocpp201#95](https://github.com/evcorehq/ocpp201/issues/95),
  [ocpp21#105](https://github.com/evcorehq/ocpp21/issues/105))
- A pending station of OCPP 2.0.1 or 2.1 can send a TransactionEventRequest
  again that a trigger asked for, when the answer got lost (E13.FR.02), also
  after other messages (Part 2, E, section 1.3.2). Before, the repeat got
  `SecurityError`, which B02.FR.09 has only for a message that the CSMS did not
  ask for. The next event of the transaction still needs a trigger of its own.
  ([ocpp201#93](https://github.com/evcorehq/ocpp201/issues/93),
  [ocpp21#103](https://github.com/evcorehq/ocpp21/issues/103))
- A station of OCPP 2.1 can connect with a new password of a network profile
  when the answer to an older change got lost. Before, the older password could
  end the newer one, and the station got HTTP 401 (B09.FR.18).
  ([ocppcore#55](https://github.com/evcorehq/ocppcore/issues/55))
- A pending station of OCPP 2.0.1 or 2.1 can send every TransactionEventRequest
  that two triggers asked for (B02.FR.02). Before, an event without its EVSE
  could count for the trigger of another EVSE, and a later one got
  `SecurityError`. An event of an EVSE that no trigger names still gets
  it (B02.FR.09).
  ([ocpp201#89](https://github.com/evcorehq/ocpp201/issues/89),
  [ocpp21#99](https://github.com/evcorehq/ocpp21/issues/99),
  [ocpp201#91](https://github.com/evcorehq/ocpp201/issues/91),
  [ocpp21#101](https://github.com/evcorehq/ocpp21/issues/101))
- For OCPP 2.1, an answer of the Decider to a NotifyEVChargingNeeds with status
  `NoChargingProfile` counts as no answer in an ISO 15118-2 session. The station
  gets `Rejected` (K15.FR.04 and K17.FR.04). `NoChargingProfile` is for ISO
  15118-20 only.
  ([ocpp21#97](https://github.com/evcorehq/ocpp21/issues/97))
- The gateway declines an offer of WebSocket compression that RFC 7692 forbids:
  with a parameter twice, or with a window that is not 8 to 15. It also declines
  `server_max_window_bits`. A station without another offer stays connected, and
  its messages are not compressed (OCPP 2.0.1 and 2.1, Part 4, section 3).
  ([ocppws#37](https://github.com/evcorehq/ocppws/issues/37))
- For OCPP 2.1, an answer of the Decider to a TransactionEvent with
  `updatedPersonalMessageExtra` and without `updatedPersonalMessage` counts as no
  answer. The station needs the text in the default language (I06.FR.02).
  ([ocpp21#95](https://github.com/evcorehq/ocpp21/issues/95))
- After a malformed answer of a station, the Command API says that the answer
  breaks the spec, and no longer "the core failed". The status code stays
  `INTERNAL`. A `command.Caller` returns the new `command.ErrInvalidAnswer` for it.
  ([#169](https://github.com/evcorehq/ocpp/issues/169))
- The engine no longer sends values that do not have the form of the spec. The
  Command API refuses the command, and an answer of the Decider counts as no
  answer. For OCPP 2.0.1 and 2.1:
  - A language must be a tag of RFC 5646, such as `en-US` and not `en_US`
    (C01.FR.17, O01.FR.17 and O02.FR.12).
  - A message with format URI must have a URI as content.
  - `ocspResult` must be an OCSPResponse, DER and then base64 encoded (M06.FR.04,
    M06.FR.08 and M06.FR.09).
  - `ocppCsmsUrl` must be a URL of RFC 3986 with a host, the scheme `ws` or `wss`,
    no user and no fragment (Part 4, section 3.1.1; RFC 6455, section 3). So
    `wss://csms.example.com:abc/ocpp` is refused. A firmware signature and an
    `exiResponse` must be base64
    encoded.
  - An identity that the CSMS gives to a station must have at most 48 characters
    of identifierString and no colon (Part 4, section 3.1.1). The one of
    SecurityCtrlr must not be empty. The CSMS refused a station that connected
    with another one.
  - A `preferredNetwork` must be a mobile country code and a mobile network code,
    such as `20404`.

  For OCPP 2.1 also:
  - A currency must be three upper-case letters (ISO 4217).
  - In an `absolutePriceSchedule`, `language` must be a language code and
    `priceAlgorithm` a URN. `digestValue` must be base64, and `receiptUrl` a URL
    of RFC 3986 with a host.
  - A certificate that the CSMS looked up in a CRL has no status Unknown
    (M07.FR.05 to M07.FR.07).
  - A charging schedule may have an `absolutePriceSchedule` or a
    `priceLevelSchedule`, and not both (K17.FR.19, K18.FR.07 and K19.FR.07).

  For OCPP 1.6, the signature of a SignedUpdateFirmware.req must be base64
  encoded (Security Whitepaper, section 6.9).
  ([ocpp16#76](https://github.com/evcorehq/ocpp16/issues/76),
  [ocpp201#74](https://github.com/evcorehq/ocpp201/issues/74),
  [ocpp201#75](https://github.com/evcorehq/ocpp201/issues/75),
  [ocpp201#76](https://github.com/evcorehq/ocpp201/issues/76),
  [ocpp201#78](https://github.com/evcorehq/ocpp201/issues/78),
  [ocpp201#80](https://github.com/evcorehq/ocpp201/issues/80),
  [ocpp201#82](https://github.com/evcorehq/ocpp201/issues/82),
  [ocpp201#85](https://github.com/evcorehq/ocpp201/issues/85),
  [ocpp21#72](https://github.com/evcorehq/ocpp21/issues/72),
  [ocpp21#73](https://github.com/evcorehq/ocpp21/issues/73),
  [ocpp21#74](https://github.com/evcorehq/ocpp21/issues/74),
  [ocpp21#88](https://github.com/evcorehq/ocpp21/issues/88),
  [ocpp21#75](https://github.com/evcorehq/ocpp21/issues/75),
  [ocpp21#76](https://github.com/evcorehq/ocpp21/issues/76),
  [ocpp21#78](https://github.com/evcorehq/ocpp21/issues/78),
  [ocpp21#81](https://github.com/evcorehq/ocpp21/issues/81),
  [ocpp21#83](https://github.com/evcorehq/ocpp21/issues/83),
  [ocpp21#85](https://github.com/evcorehq/ocpp21/issues/85))
- OCPP 2.1: a password for `NetworkConfiguration` with an empty instance no
  longer counts as the password of the station.
  ([ocpp21#89](https://github.com/evcorehq/ocpp21/issues/89))
- OCPP 2.1: a local time that a station reports can be a leap second, such as
  `2017-01-01T00:59:60+01:00`. A second 60 that is no leap second is refused.
  ([ocppapi#74](https://github.com/evcorehq/ocppapi/issues/74))
- OCPP 2.1: a charging schedule with `useLocalTime` keeps the hour of its
  `startSchedule`. The spec says to disregard the offset (Datatypes, section
  2.19; K01.FR.90). Before, the engine sent `10:00:00+02:00` as `08:00:00Z`, so
  the schedule started at another local time.
  ([ocpp21j#48](https://github.com/evcorehq/ocpp21j/issues/48),
  [ocppapi#72](https://github.com/evcorehq/ocppapi/issues/72))
- OCPP 2.0.1 and 2.1: the engine reads an integer such as `1.0` or `1e0`, as
  JSON Schema draft 6 defines it, in the message of a pending station and in the
  answer to a request for variables or monitors. Before, it refused a message
  that the CSMS had asked for (B02.FR.02), and the operator got an error for a
  right answer.
  ([ocpp201#72](https://github.com/evcorehq/ocpp201/issues/72),
  [ocpp21#70](https://github.com/evcorehq/ocpp21/issues/70))
- The Command API refuses a checksum of a firmware that is not 32 hexadecimal
  digits, and the parameters of VoltVar for another DER control (OCPP 2.1,
  Datatypes, section 2.82).
  ([ocpp201#70](https://github.com/evcorehq/ocpp201/issues/70),
  [ocpp21#67](https://github.com/evcorehq/ocpp21/issues/67),
  [ocpp21#68](https://github.com/evcorehq/ocpp21/issues/68))
- A trigger for the TransactionEvent of every EVSE lets a pending station of OCPP
  2.0.1 or 2.1 send each transaction only once (B02.FR.09).
  ([ocpp201#68](https://github.com/evcorehq/ocpp201/issues/68),
  [ocpp21#65](https://github.com/evcorehq/ocpp21/issues/65))
- A session of a program that closed its queue stops the timer that wakes it.
  Before, the timer tried again every 5 seconds without end.
  ([#161](https://github.com/evcorehq/ocpp/issues/161))
- The core refuses an `OCPP_QUEUE_URL` with a `#`, or with an `@` that is not
  escaped in its path or its options. Before, the error of the connection could
  show the password of a Unix socket.
  ([ocppqueue#25](https://github.com/evcorehq/ocppqueue/issues/25))
- `Relay.Drain` of the gateway ends when the program closed the queue before.
  ([ocppgateway#55](https://github.com/evcorehq/ocppgateway/issues/55))
- The Command API refuses a certificate that is not PEM encoded in
  CertificateSigned, InstallCertificate and UpdateFirmware (A00.FR.507). It also
  refuses a PEM block that is no certificate, such as a private key, also when
  its lines are indented.
  ([ocpp16#71](https://github.com/evcorehq/ocpp16/issues/71),
  [ocpp16#74](https://github.com/evcorehq/ocpp16/issues/74),
  [ocpp201#63](https://github.com/evcorehq/ocpp201/issues/63),
  [ocpp201#66](https://github.com/evcorehq/ocpp201/issues/66),
  [ocpp21#60](https://github.com/evcorehq/ocpp21/issues/60),
  [ocpp21#63](https://github.com/evcorehq/ocpp21/issues/63))
- The Command API refuses a location that does not begin with the scheme of a URI
  in GetDiagnostics, GetLog, PublishFirmware and UpdateFirmware.
  ([ocpp16#73](https://github.com/evcorehq/ocpp16/issues/73),
  [ocpp201#65](https://github.com/evcorehq/ocpp201/issues/65),
  [ocpp21#62](https://github.com/evcorehq/ocpp21/issues/62))
- No session is left when a core hangs while another one ends the connection. A
  session that the first core starts too late ends at once. Before, it stayed
  until the station connected again (ADR 0043).
  ([#154](https://github.com/evcorehq/ocpp/issues/154))
- The Command API refuses a SetVariables that sets one variable twice, also when
  only one of the entries has an empty instance (OCPP 2.0.1 and 2.1, B05.FR.13).
  ([ocpp201#60](https://github.com/evcorehq/ocpp201/issues/60),
  [ocpp21#57](https://github.com/evcorehq/ocpp21/issues/57))
- The Command API refuses an UpdateFirmware for a station of OCPP 2.0.1 or 2.1
  that has a signature without a certificate, or the reverse (L01.FR.09 and
  L01.FR.11). One with neither is use case L02, and is still allowed.
  ([ocpp201#61](https://github.com/evcorehq/ocpp201/issues/61),
  [ocpp21#58](https://github.com/evcorehq/ocpp21/issues/58))
- A list of the PostgreSQL stores takes a limit above the largest int32 as the
  largest int32. Before, some lists wrapped it to another number.
  ([#156](https://github.com/evcorehq/ocpp/pull/156))
- After `SetOperatorDecider`, a request that began before can no longer connect
  the old Decider again. After `DeleteOperator`, it can no longer bring the
  operator back in memory.
  ([#152](https://github.com/evcorehq/ocpp/pull/152))
- A gRPC call without a valid token is refused at once, also when its message
  never comes. Before, it stayed open.
  ([#152](https://github.com/evcorehq/ocpp/pull/152))
- A URL of the REST API that is not UTF-8 gets 400, not 500.
  ([#152](https://github.com/evcorehq/ocpp/pull/152))
- The install check `scripts/station` shows why the engine refused the Reset, and
  ends at once. ([#152](https://github.com/evcorehq/ocpp/pull/152))
- A station of OCPP 2.1 that refuses a new password of a network profile can
  still connect with the older one (A01.FR.04). Before, the core refused it with
  HTTP 401 when a third password was in the same SetVariables.
  ([#146](https://github.com/evcorehq/ocpp/pull/146))
- An accepted password of a network profile no longer counts as one of the 4
  that wait for an answer (OCPP 2.1). Before, four of them blocked every later
  change of the password and the network profile.
  ([#146](https://github.com/evcorehq/ocpp/pull/146))
- A late answer to another CALL with the same message ID no longer ends the
  change of a password or of a security profile.
  ([#146](https://github.com/evcorehq/ocpp/pull/146))
- A trigger ends when an accepted station answers it, also after a reboot into
  Pending, and a trigger for one certificate does not allow a request for
  another one (OCPP 2.0.1 and 2.1, B02.FR.09). OCPP 1.6 follows the same rule
  for the connectors.
  ([#146](https://github.com/evcorehq/ocpp/pull/146))
- The Command API refuses a SignedUpdateFirmware without a certificate or a
  signature (OCPP 1.6, L01.FR.09 and L01.FR.11), and a DER control that the spec
  forbids (OCPP 2.1, R04.FR.12 and errata 2026-09, item 2.30).
  ([#146](https://github.com/evcorehq/ocpp/pull/146))
- The Command API names every rule that a refused request breaks, not only the
  first one. ([#146](https://github.com/evcorehq/ocpp/pull/146))
- A station that loses its connection while the queue is away for more than 30
  seconds is offline once the queue is back. Before, GetStation could show it as
  connected until it connected again.
  ([ocppgateway#53](https://github.com/evcorehq/ocppgateway/pull/53))
- No error at the start shows a part of the password of the queue or of the
  database, also when a `/` or a `?` in it is not escaped.
  ([#146](https://github.com/evcorehq/ocpp/pull/146))
- A stop of a transaction is never lost because the Decider gives no answer (OCPP
  1.6, section 4.10). The core stores it, and answers without an idTagInfo
  (ADR 0050). ([ocpp16#68](https://github.com/evcorehq/ocpp16/issues/68))
- A report without characteristics of a variable keeps those that the core has
  (OCPP 2.0.1 and 2.1, B07.FR.09). Before, a SummaryInventory deleted them.
  ([ocpp201#53](https://github.com/evcorehq/ocpp201/issues/53))
- Meter values of a transaction that a station of OCPP 1.6 sends again after a
  lost answer are stored once. ([ocpp16#64](https://github.com/evcorehq/ocpp16/issues/64))
- GetState of the Data API shows the last meter values of a connector that arrived
  outside a transaction, also when the clock of the station went back.
  ([ocpp16#65](https://github.com/evcorehq/ocpp16/issues/65))
- A Decider that hangs delays the stations of other operators for 5 seconds at
  most. It could be 10 seconds (ADR 0017).
  ([#123](https://github.com/evcorehq/ocpp/pull/123))
- A command that the core refuses no longer shows the text of a database error to
  the CSMS. It could name the address and the user of the database. The log has
  the text.
  ([#122](https://github.com/evcorehq/ocpp/pull/122))
- A station that stored a new password, but whose answer got lost, can always
  connect with it (A01.FR.03). Before, 4 later changes locked it out.
  ([#118](https://github.com/evcorehq/ocpp/pull/118))
- A station that changes its security profile while no core runs can go back to
  its old profile (A05.FR.08). The core took the late Connect as a successful
  connection and refused the old profile. The same happened after a Connect that
  failed halfway, and after one without a subprotocol that the core serves.
  ([#126](https://github.com/evcorehq/ocpp/issues/126),
  [#127](https://github.com/evcorehq/ocpp/issues/127))
- A station that the core refuses is offline. Before, it could stay online when
  its first Connect failed halfway and the second one was refused.
  ([#138](https://github.com/evcorehq/ocpp/issues/138))
- DeleteStation never deletes a station that the CSMS created again after the
  request timed out.
  ([#139](https://github.com/evcorehq/ocpp/issues/139))
- A Decider that is slow or hangs delays the stations of other operators by about
  1 second. Before, a slow one could delay them for 20 seconds, so that the gateway
  refused them. A Decider that needs more than 1 second for an answer now loses
  calls in a burst: those messages get the fallback of ADR 0017 (ADR 0048).
  ([#123](https://github.com/evcorehq/ocpp/pull/123),
  [#147](https://github.com/evcorehq/ocpp/pull/147))
- A Decider that works no longer counts as one that hangs because other ones took
  every place. ([#147](https://github.com/evcorehq/ocpp/pull/147))
- A command never reaches the station after its caller gave up, also when the
  core that had the caller stopped.
  ([#118](https://github.com/evcorehq/ocpp/pull/118))
- With several cores, a core that hangs can no longer undo what another one saved
  since. Before, its late save could make an accepted station pending again, or
  store data of a station that was deleted (ADR 0033).
  ([#118](https://github.com/evcorehq/ocpp/pull/118))
- A core that hangs before it loads the session can no longer undo what another
  one saved since, or bring back a station that was deleted (ADR 0043).
  ([#151](https://github.com/evcorehq/ocpp/pull/151))
- A station that is deleted while another core saves its data leaves nothing of
  its identity behind: no transaction, event or message ID (ADR 0033).
  ([#151](https://github.com/evcorehq/ocpp/pull/151))
- Deleting a station with a long history no longer holds up the events of the
  other stations.
  ([#151](https://github.com/evcorehq/ocpp/pull/151))
- The last connector status that arrives counts. Before, a station that set a fast
  clock back kept an old status until the clock caught up.
  ([#118](https://github.com/evcorehq/ocpp/pull/118))
- A station that answers no command no longer causes more and more work in the
  core. After an hour with one command each 10 seconds, it was about 1,000 queue
  messages a minute. Now it is 2.
  ([#148](https://github.com/evcorehq/ocpp/pull/148))
- A database fault while the core ends the password of one command no longer gives
  an error to the caller of another command, and no longer takes that one back.
  ([#148](https://github.com/evcorehq/ocpp/pull/148))
- A command that one core takes while another core ends the connection hears at
  once that the station is offline, and its new password ends. Before, its caller
  waited for the timeout. ([#148](https://github.com/evcorehq/ocpp/pull/148))
- A station of OCPP 2.0.1 or 2.1 that sends a message again gets the same answer
  for the last 16 messages, not 4.
  ([#118](https://github.com/evcorehq/ocpp/pull/118))
- A Charge Point that sends its StartTransaction.req again gets the same answer
  (OCPP 1.6, section 3.7.1). Before, a second transaction started.
  ([#117](https://github.com/evcorehq/ocpp/pull/117))
- A trigger lets a pending station send only what the CSMS asked for: not after
  the message came, and one message for each EVSE (OCPP 2.0.1 and 2.1,
  B02.FR.09; OCPP-J 1.6, errata 3.8).
  ([#117](https://github.com/evcorehq/ocpp/pull/117))
- The Command API refuses a SetDERControl without the control field of its
  controlType (OCPP 2.1, R04.FR.16).
  ([#117](https://github.com/evcorehq/ocpp/pull/117))
- An answer to a CALL that the station never received changes nothing. Before,
  it could end the old password.
  ([#117](https://github.com/evcorehq/ocpp/pull/117))
- The log of a CALLRESULTERROR no longer has its errorDescription. It can quote
  a PIN or a password (OCPP 2.1, C04.FR.04).
  ([#117](https://github.com/evcorehq/ocpp/pull/117))
- The gateway and the modules for OCPP-J, certificates and the websocket also have
  their latest fixes. See the changelogs of ocppgateway, ocppsecurity, ocppws,
  ocpp16j, ocpp201j and ocpp21j.
  ([#117](https://github.com/evcorehq/ocpp/pull/117))
- A timeout of the database or the queue no longer shows their address and user
  to the client of an API. The log has them.
  ([#115](https://github.com/evcorehq/ocpp/pull/115))
- The API closes the connection of a client without the token that announces a
  body and never sends it. Before, the connection stayed open.
  ([#115](https://github.com/evcorehq/ocpp/pull/115))
- The Administration API refuses a Decider address whose host has one of
  `% / ? # @` or a blank, such as `[fe80::1%eth0]:9090`. Such an address locked
  the operator out of its APIs.
  ([#115](https://github.com/evcorehq/ocpp/pull/115))
- The core no longer writes a part of the database password to standard error
  when a character of it is not escaped in `OCPP_DATABASE_URL`.
  ([#115](https://github.com/evcorehq/ocpp/pull/115))
- A stop while the core still starts exits with code 0.
  ([#115](https://github.com/evcorehq/ocpp/pull/115))
- `compose.yaml` gives the core 20 seconds to stop. Docker could kill it after
  10 seconds, in the middle of a message.
  ([#115](https://github.com/evcorehq/ocpp/pull/115))
- The Helm chart starts the pods again when `database.enabled` changes.
  ([#115](https://github.com/evcorehq/ocpp/pull/115))
- The check of an install deletes its station also when the station could not
  connect.
  ([#115](https://github.com/evcorehq/ocpp/pull/115))
- Two or more Deciders that hang at the same time stop the stations of the other
  operators for 5 seconds at most, not until the deadline of each call. A
  Decider that hangs gets one call at a time until it answers, and the calls to
  all Deciders together leave 16 of the 64 receivers free (ADR 0017,
  [#116](https://github.com/evcorehq/ocpp/pull/116)).
- DeleteStation can no longer delete a new station with the same identity. It
  could when the connection to the queue failed at the end of the removal: the
  queue gave the removal again, after the client had its answer.
  ([#114](https://github.com/evcorehq/ocpp/pull/114))
- A late message of a station that was deleted closes its connection once, with
  the reason that the station was removed. Before, a second Close gave a wrong
  reason.
  ([#114](https://github.com/evcorehq/ocpp/pull/114))
- DeleteStation also deletes `failureReason` of `costDetails` (OCPP 2.1), a free
  text of the station (ADR 0033).
  ([#113](https://github.com/evcorehq/ocpp/pull/113))
- DeleteStation is faster for a station with many transactions: it sends one
  statement for 500 of them. Before, it sent two for each one.
  ([#113](https://github.com/evcorehq/ocpp/pull/113))
- A MeterValues.req of OCPP 1.6 in a long transaction takes less memory and time.
  Before, the cost grew with the square of the number of stored meter values.
  ([#113](https://github.com/evcorehq/ocpp/pull/113))
- A CALLRESULTERROR of OCPP 2.1 goes out with the next delivery of the message
  when the queue fails at the first one (FR.06). Before, it got lost.
  ([#112](https://github.com/evcorehq/ocpp/pull/112))
- With several cores, a CALL can no longer go out twice after the station
  connects again. A command that waits for its turn while the station reconnects
  now gets Unavailable, and nothing is sent. Before, it went out on the new
  connection.
  ([#112](https://github.com/evcorehq/ocpp/pull/112))
- With several cores, the Command API no longer says that nothing was sent for a
  CALL that another core sends.
  ([#112](https://github.com/evcorehq/ocpp/pull/112))
- With several cores, a CALL that waits behind another one no longer gets lost
  when two cores save the connection at the same time.
  ([#112](https://github.com/evcorehq/ocpp/pull/112))
- `session.Runner.Call` with a context that ended no longer sends the CALL when
  the program has no `Exchange`.
  ([#112](https://github.com/evcorehq/ocpp/pull/112))
- With `OCPP_TELEMETRY_PAYLOADS`, the traces no longer show these secrets:
  - the token that a TokenReader read, which can be the PIN of a driver
    (OCPP 2.0.1 and 2.1, C04.FR.04)
  - the payload of a signed message that breaks a rule, and its signature
  - settings of a vendor such as AuthToken, WifiPSK and WifiPwd
  ([#110](https://github.com/evcorehq/ocpp/pull/110))
- With `OCPP_TELEMETRY_PAYLOADS`, a caller without the API token can no longer
  write its request into the traces.
  ([#110](https://github.com/evcorehq/ocpp/pull/110))

### Documentation

- ADR 0049: a small install will run the gateway and the core as one program,
  without Redis or Valkey. Decided, not built.
  ([#150](https://github.com/evcorehq/ocpp/pull/150))

### Build System

- A release starts the update of the apt and dnf repository and of the Homebrew
  tap, which looked for a new version only once a day.
- The integration tests run on PostgreSQL 16, the oldest version that EVCore
  supports. `testkit` v0.2.0 starts it.

## [v0.11.1] - 2027-01-01

### Bug Fixes

- A pending station may send the message of a trigger only after a valid answer
  that accepts it (OCPP 1.6, section 4.2; OCPP 2.0.1 and 2.1, B02.FR.09). An
  answer such as `{"STATUS":"Accepted"}`, or one with an unknown field, was
  enough.
- The core saves the end of a trigger before it handles the message. A fault of
  the database after it could let a station send the message of one trigger
  twice (B02.FR.09).
- The time of a leap second with a fraction, such as `23:59:60.9Z`, no longer
  comes after a later time.
- The time to take a message from the queue no longer grows with the number of
  messages in work.
- Helm chart: with ocpp-proxy, a network policy lets only the proxy reach the
  gateway. Every pod of the cluster could connect to it around the proxy.
- When the core stops, the last calls to a Decider that does not answer no
  longer open a connection that nobody closes.

### Documentation

- `docs/install.md` and the notes of v0.11.0 tell you to stop every core of
  v0.10.0 before the update.

### Build System

- A new major version, such as `/v2`, no longer stops the API check of CI and
  `make api-diff`. They read the old module path from the old commit.
- `scripts/release.sh` succeeds when the Release workflow creates the GitHub
  release first.
- The release notes keep a link whose label and definition differ in case.
- `make pkgsite` runs in the foreground, so it shows why it cannot start.

## [v0.11.0] - 2026-12-31

### ⚠ BREAKING CHANGES

- The gateway needs an organizationName in its certificate (A00.FR.509). It does
  not start with a domain-validated certificate, for example from Let's Encrypt.
  Use an organization-validated one, or one of your own CA, as
  `docs/certificates.md` shows. Check the ones in `OCPP_TLS_CERT_DIR` too:
  the gateway warns, and serves the default certificate for that host name.
- A command with a missing or wrong field, or for a message that the CSMS does
  not send, answers `INVALID_ARGUMENT` in every OCPP version. Nothing is sent.
- A command whose answer has the results of another request answers `INTERNAL`
  with the rule that the station broke: SetVariables (B05.FR.01 to B05.FR.03),
  GetVariables (B06.FR.01 to B06.FR.03), SetVariableMonitoring (N04.FR.01 and
  N04.FR.02) and ClearVariableMonitoring (N06.FR.05).
- `OCPP_LOG_LEVEL` takes only `debug`, `info`, `warn` and `error`. The core does
  not start with another value, such as `info+2`.
- Helm chart: a Secret in `existingSecret` needs the key `queue-password` when
  `queue.enabled` is true, and its `queue-url` holds the same password.
- Helm chart: network policies let only the core and the gateway reach the
  queue, and only the core and ocpp-proxy reach the database. Set
  `networkPolicy: false` to turn them off.
- `OCPP_STATION_CA_FILE` needs the new `OCPP_STATION_CRL_FILE`, with the
  certificate revocation list of each CA. The gateway refuses a station
  certificate that its CA revoked, or whose CA has no current list ("The CSMS
  SHALL verify the validity of the certificate with the certificate authority
  server", OCPP 2.0.1 and 2.1, A00.FR.705; OCPP 1.6, A00.FR.704).
  `docs/certificates.md` shows how to make the lists.
- Helm chart: the Secret in `gateway.stationCaSecret` needs the key `ca.crl` too.
- Stop every core of v0.10.0 before the update. It cannot read the new form of
  the messages that the CSMS asked a pending station for.

### Bug Fixes

- A station with security profile 3 may boot without a serialNumber, which is
  an optional field. Only a serialNumber that differs from the certificate is
  refused (B01.FR.11 and B01.FR.12).
- A message of a station that was deleted, and then created again, no longer
  goes to the new station.
- After an outage of the database, the core waits until each gateway could send
  a heartbeat. It ended the connections of a gateway that worked, when the
  database hung or came back just before a check.
- The traces hide the idToken and the additionalIdToken of the type KeyCode, the
  PIN of a driver (C04.FR.04).
- A trigger that goes out before the first BootNotification of an OCPP 1.6
  station is kept (section 4.2).
- The new password of a command that a core could not send in time is no longer
  valid.
- When two cores take the same command, the slower one leaves it to the other.
  It took the command out of the outbox of the other core, ended the change of
  its password, and told the caller that the command failed.
- A GetState for an OCPP 1.6 station, and each operation of the OperatorService,
  answers `NOT_FOUND` for an id with the character U+0000. It answered
  `INTERNAL`.
- The traces no longer show the shared secret of a VPN (OCPP 2.1, `VPNKey`).
- The text of an internal fault goes to the log and not to the client of an API.
  It could name the host of the database.
- A station that connects while its security profile goes up no longer keeps a
  connection with the lower one (A05.FR.07).
- A password that never went out to the station is no longer valid. The core went
  on taking the password of a command that was taken back, or that waited when
  the connection closed.
- DeleteStation removes the idToken of an Updated event whose `seqNo` is
  negative too (OCPP 2.0.1 and 2.1).
- Helm chart: the queue has a password. The containers run without root rights,
  and with no privilege that they do not need.
- A Charge Point of OCPP 1.6 with the status Pending or Rejected gets
  SecurityError for a message that it may not send (OCPP-J errata v1.0, item
  3.8).
- A station with the status Pending may send a triggered message only after it
  accepted the command that asks for it, and only for the same connector or
  report (OCPP 1.6 sections 4.2 and 5.17; OCPP 2.0.1 and 2.1, B02.FR.09 and
  F06.FR.04). A migration keeps the messages that were asked for before.
- A leap second in a dateTime is accepted, and a dateTime of OCPP 1.6 keeps
  every digit of its fraction.
- The answer to a repeated BootNotification or Heartbeat of OCPP 2.0.1 and 2.1
  has the current time (G02.FR.03).
- A 2.1 station can send many SEND messages while its CALL waits (OCPP-J 2.1,
  section 4.2.4). The gateway closed it after 16 frames.
- A MeterValues.req that the queue delivers again is stored once in its
  transaction (OCPP 1.6).
- After an outage of the queue, the core gives each gateway time for a new
  heartbeat. It ended the stations of every gateway.
- With two cores, a queued command goes out when the one before it times out,
  also when the clocks of the cores differ.
- A command does not go out when its caller left while it was being posted.
- A station can connect again when the session of its old connection was already
  gone. The core tried the same work again without an end.
- A Decider that needs more than 0.5 seconds gets every call of a burst of
  stations. The core gives up on a Decider only when it answers nothing for 5
  seconds.
- The core asks a Decider that was away again after 2 seconds at most. It could
  take two minutes. It also opens a new connection when the old one is dead.
- A long refusal of a command keeps its status code. Many gRPC clients got
  `INTERNAL`.
- The core does not close a CSMS that keeps its event stream alive with pings.
- The Data API answers `NOT_FOUND` for a station id with U+0000, and
  `INVALID_ARGUMENT` for a page token with one. It answered `INTERNAL`.
- DeleteStation of a station with many Updated events is fast. The time grew
  with the square of their number.
- The health check works for each certificate that the core serves with, also one
  without the name `localhost`.
- `ocpp-setup` reads `/etc/ocpp/ocpp.env` as systemd does: with blanks and
  quotes, and the last line of a setting counts.
- Helm chart: a new install after `helm uninstall` works. The Secret stays, with
  the password of the volumes that stay.
- Helm chart: the PostgreSQL of the chart takes the connections of every
  replica of the core, and of the ones that an update adds.
- Docker Compose runs the gateway that `go.mod` names. It ran v0.2.0.
- The example `csms201` takes a station that reports its serialNumber.
- A GetCompositeSchedule.conf of OCPP 1.6 with a `startSchedule` is refused
  (errata v4.0, item 3.57), and so is a PublishFirmwareStatusNotificationRequest
  with status Published and no location (OCPP 2.0.1, Messages, section 1.42.1;
  OCPP 2.1, section 1.61.1).

### Documentation

- The Events API explains how to join the data of a periodic event stream with
  its monitor (OCPP 2.1, N11.FR.04).

### Build System

- Each pull request runs the strictness suite of `ocpp-conformance`: rules of the
  OCPP spec against the real engine, built with the change. `AGENTS.md` says what
  to do when a rule fails.
- CI keeps the Go modules and the compiled code between runs, and skips its jobs
  on `main` when a pull request passed with the same files.
- `govulncheck` runs in the Test job of a pull request. The Security workflow
  runs every Sunday only.
- A pull request builds the Linux packages for amd64 only, and CI tests them on
  the three Linux systems at the same time. A `release/` branch still builds
  every platform.
- `scripts/release.sh` does not fuzz again: Full tests did it for the same files.
- `tools/template` has the same workflows.
- By default, `make test-fuzz` runs each target for a number of inputs, not for
  a time. With a time, Go can fail when no input failed.

## [v0.10.0] - 2026-12-30

### ⚠ BREAKING CHANGES

- The generated package `postgres/gen` follows the queries: the parameters of
  `ListTransactionEvents`, `PutVariables` and `SetTransactionMessages` changed.
  Use the stores of `postgres`, not the generated code.

### Features

- OCPP 2.1: a network profile can have its own password, as B09.FR.16 and
  B09.FR.18 ask. The core keeps the password of each slot, and takes the one of
  the slot that the station uses.
- `settings.LocalAPI` returns where the core serves its APIs.

### Bug Fixes

- A connection request with U+0000 in the station identity gets HTTP 404. The
  database refused the query, and the core tried the same request again without
  an end.
- DeleteStation removes the `source` of the events too. It held a hash that gave
  the idTag back (ADR 0033). A migration does the same for the stations that are
  deleted already.
- DeleteStation reads each transaction once. The time grew with the square of
  the number of transactions, so a station with many of them got no answer
  within 30 seconds.
- A late save of a running OCPP 1.6 transaction no longer removes its
  StopTransaction.
- A CALL whose message ID holds U+0000, and a NotifyReport with U+0000 in a
  value, are saved. The station got InternalError.
- The Administration API answers `INVALID_ARGUMENT` for a control character in a
  certificate subject or a page token, and `NOT_FOUND` for one in the id of
  GetStation. It answered `INTERNAL`.
- A command goes out when the one before it times out. It waited for the next
  message of the station.
- A command that had no turn within the timeout answers `UNAVAILABLE`: it was
  not sent. It answered `DEADLINE_EXCEEDED`, so a client could not repeat it
  safely.
- A command that got an error no longer goes out later.
- A command gets its answer also when the save after the answer fails.
- A queued command that a station may no longer get after its BootNotification
  is not sent, and answers `FAILED_PRECONDITION`.
- A new connection of a station ends the waiting commands of the older one at
  once, and a lost Closed no longer keeps the message IDs of the older one.
- An answer of a station that breaks the frame format ends its command with
  `INTERNAL`, and the next command goes out.
- OCPP 2.0.1 and 2.1: a CALL that a station sends again with the same message ID
  gets the answer again (Part 4, section 4.1.4).
- A command that the queue delivers again after its deadline does not answer
  `UNAVAILABLE` when it went out before.
- A core that stops lets the open API requests end first, for up to 5 seconds. A
  command got `UNAVAILABLE`, which says that nothing was sent, although the
  station had run it. A command without an answer at the end gets
  `DEADLINE_EXCEEDED`.
- The core goes on when the queue server is away, and tries again each second.
  It ended.
- The core ends when its API listener fails, so that its supervisor starts it
  again. It went on without an API.
- A renewed certificate in `OCPP_API_TLS_CERT_FILE` needs no restart. The core
  kept the old one, and `ocpp healthcheck` then failed.
- A Decider that hangs no longer stops the stations of the other operators: at
  most 32 calls to one Decider run at once (ADR 0017).
- The core takes the messages of up to 64 stations at once, on 40 database
  connections. A few slow stations held up all others.
- A message whose handling fails comes again after a pause that grows up to 5
  seconds. It came again at once, without an end.
- A Connect that waited in the queue while no core ran no longer closes the
  newer connection of its station (ADR 0030).
- DeleteStation and the other work on a station end when the answer is lost, and
  do not run twice.
- REST and MCP give an answer of more than 4 MiB. They answered 429.
- `/mcp` works behind a reverse proxy on the same host. It answered 403.
- The API closes a connection on which nothing happens for 2 minutes.
- `ocpp healthcheck` reads the address and the certificate as the core does, and
  uses no proxy.
- The health service says `NOT_SERVING` until the core takes messages, and from
  the moment it stops.
- The payloads in the traces hide a password in a URL that is not escaped, and
  the key of a VPN that has no password.
- The core forgets a deleted operator, and closes the connection to its Decider.
- The Helm chart gives the core one hour for its start, so that Kubernetes does
  not stop a long migration.
- A message of a station with a time before the year 1 no longer stops the event
  stream of REST and the reads of that station. The APIs give the first time that
  they can hold, `0001-01-01T00:00:00Z`.
- OCPP 2.0.1 and 2.1: an answer of the Decider with a time that is not valid
  counts as no answer. The engine changed the time and sent it.
- The example `csms201` answers a Plug and Charge request with `CertChainError`
  (C07.FR.17). It answered CALLERROR.
- A message of OCPP 2.0.1 with an integer such as `1e9223372036854775807` gets a
  CALLERROR. It stopped the core.

### Performance Improvements

- The Data API reads a page of OCPP 1.6 transactions from an index. It sorted
  all transactions of the station for each page.

### Documentation

- `CONTRIBUTING.md` says when the module path needs the major version, such as
  `/v2`.

### Build System

- `scripts/release.sh` also stops for an untracked file, and removes the local
  tag when a hook or a rule declines it at every push address of origin, so the
  release can run again.
- `make api-diff`, the check for a breaking change in CI and the annotations of
  CI handle a base without a `go.mod`, a long list of commits and a file name
  with a comma. `tools/template` has the same fixes.
- CI shows the last diagnostic of a tool also when its output has no line break
  at the end.

## [v0.9.0] - 2026-12-29

### ⚠ BREAKING CHANGES

- A command whose connection closes after the CALL went out answers
  `DEADLINE_EXCEEDED` (HTTP 504), because the station may have run it. It
  answered `UNAVAILABLE`, which says that nothing was sent. In Go,
  `session.Runner.Call` returns `session.ErrNoAnswer`.
- The Command API refuses each request that breaks a rule of the use cases of
  OCPP 2.0.1 and 2.1 for the CSMS, with `INVALID_ARGUMENT`. An example is a
  TxProfile without a transactionId (K01.FR.03). The documentation of the
  packages `dispatch` of ocpp201 and ocpp21 lists the rules.
- The Command API refuses a command for a station of OCPP 1.6 that the status of
  the station does not allow (section 4.2), with `FAILED_PRECONDITION`: every
  command in status Rejected, and the start and stop of a transaction in status
  Pending.
- An answer of the Decider that breaks a rule of the spec counts as no answer,
  for example an evseId with status NotAtThisLocation (C01.FR.22).
- SetOperatorDecider without `decider_address` answers `INVALID_ARGUMENT`. It
  removed the Decider. An empty text still removes it.
- SetSecurityProfile answers `FAILED_PRECONDITION` for profile 1 or 2 of a station
  without a password. The station got HTTP 401 at each connection.

### Bug Fixes

- DeleteStation keeps the meter values and the other decimals in the events of a
  station of OCPP 2.0.1 or 2.1. It emptied them, and the event stream of the
  REST API then stopped at the first such event.
- DeleteStation keeps the empty idToken of type `NoAuthorization`. It got a
  pseudonym, and the transactions of the deleted station then answered 500.
- ListVariables answers for a station of OCPP 2.0.1 whose variables have a type
  or characteristics. It answered 500.
- A REST request without a body is read as `{}`, so a missing required field is
  refused. ClearDERControl without a body cleared every scheduled DER control.
  Text after the message is refused too.
- A message of a station that the engine applies again, because it could not
  save the session, does not add the same event a second time.
- A StatusNotification of OCPP 1.6 that is older than the stored status gives an
  event. The engine answered it and dropped it. The state keeps the newer one.
- A time of the Decider with more than 3 decimals is cut to 3 for a station of
  OCPP 2.0.1 or 2.1 (Part 2, section 2.1.4). It made the whole answer invalid.
- The log has the error of a Decider that gave no valid answer, also when the
  station gets the fallback answer.
- A command whose answer has a JSON name twice gives that answer. It gave
  `INTERNAL`, although the station had run the command.
- A Pending station of OCPP 2.1 may send the SignCertificateRequest that the CSMS
  asked for with the trigger `SignV2G20Certificate`.
- Subscribe refuses each `afterEventId` that the engine never gave with
  `INVALID_ARGUMENT`. Before, it did so only when no later event existed, and a
  client could miss events after a restore of the database.

### Build System

- `make test-fuzz` fails when a package does not compile. Before, it left out the
  fuzz targets of that package and passed.
- CI also shows the compile errors of `go vet` at their line in the pull request.

## [v0.8.0] - 2026-12-29

### ⚠ BREAKING CHANGES

- SetSecurityProfile without `securityProfile` answers `INVALID_ARGUMENT` (HTTP
  400). It set profile 0, which lets the station connect without a password. In
  Go, the field is a pointer.
- The engine refuses more requests of the Command API that it changed in
  silence before, with `INVALID_ARGUMENT`: an empty list, a name that is twice
  in an object, and an idToken of type `NoAuthorization` for a station of OCPP
  1.6. ClearTariffs with an empty `tariffIds` cleared every tariff (I10.FR.01).

### Features

- The engine answers GetCertificateChainStatus of OCPP 2.1 (use case M07) with
  the answer of the Decider, or with status Failed for each certificate. It
  answered CALLERROR NotSupported.

### Bug Fixes

- A StopTransaction of OCPP 1.6 with a transaction id that the engine does not
  know, such as -1 (errata v4.0, item 3.18), gives a StopTransaction event. The
  CSMS did not learn its meterStop.
- A start by button gets status Accepted when the Decider gives no answer
  (OCPP 2.0.1 and 2.1, C02.FR.02). It got CALLERROR InternalError. The
  other fields of an answer without `idTokenInfo` still go to the station.
- `PUT /v1/stations/{stationId}/certificate-subject` works again. Since v0.6.0
  it answered 400 to every request.
- The HTTP API answers 401, 403 and 503 with a status in JSON, as the OpenAPI
  document says. Before, the answer was plain text.

### Build System

- On macOS too, `make test-coverage` fails when a test fails, and
  `make test-bench` when a benchmark fails. The Makefile of
  `tools/template` has the same fix.

## [v0.7.0] - 2026-12-29

### ⚠ BREAKING CHANGES

- The engine refuses a ClearChargingProfile for a station of OCPP 2.0.1 or 2.1
  that breaks its use case, with `INVALID_ARGUMENT` (HTTP 400), and sends
  nothing. The request must have either `chargingProfileId`, or
  `chargingProfileCriteria` with `evseId`, `chargingProfilePurpose` or
  `stackLevel` (Part 2, K10.FR.02). In OCPP 2.1 the purpose must not be
  ChargingStationExternalConstraints or LocalGeneration (K10.FR.06).

### Features

- `CreateStation` and `SetAuthorizationKey` make a password that a station of
  any OCPP version can use. `authorization_key` has it in hexadecimal digits for
  OCPP 1.6, and the new `basic_auth_password` as a text for OCPP 2.0.1 and 2.1
  (Part 2, A00.FR.205). Before, the engine made one for OCPP 1.6 only.

### Bug Fixes

- The engine sends no decimal with more than six decimal places to a station of
  OCPP 2.1 (Part 2, Generic, section 2.1.4). It refuses the command with
  `INVALID_ARGUMENT`.

## [v0.6.1] - 2026-12-29

### Bug Fixes

- `/openapi.json` names `http://localhost:8080` as the default server, and no
  longer `https://localhost:8080`: a new engine has no TLS certificate. Set the
  server variable `scheme` to `https` for an engine that has one.

## [v0.6.0] - 2026-12-29

### ⚠ BREAKING CHANGES

- One Command, Events and Data API serves the stations of every OCPP version
  ([ADR 0044](docs/adr/0044-one-api-for-every-version.md)). It replaces the three
  APIs of OCPP 1.6, 2.0.1 and 2.1, and their paths and gRPC services are gone:

  | Before | Now |
  | --- | --- |
  | `/v1/stations/{id}/ocpp16/{Action}`, `…/ocpp201/{Action}`, `…/ocpp21/{Action}` | `/v1/stations/{id}/commands/{Action}` |
  | `/v1/ocpp16/events` and its two siblings | `/v1/events` |
  | `GetChargePoint`, `GetChargingStation`: `/v1/stations/{id}/ocpp16` and its siblings | `GetState`: `/v1/stations/{id}/state` |
  | The MCP tools `ocpp16_Reset`, `ocpp201_Reset`, `ocpp21_Reset` | `Reset` |

  A command has the form of OCPP 2.1. The connection of the station gives its
  version, so the caller does not send it.
- REST and MCP use the values of the spec: `"OnIdle"`, not
  `"RESET_ENUM_TYPE_ON_IDLE"`. A decimal is a number, not a text. A request with
  an unknown field or value gets an error. Before, REST ignored it.
- One event stream has the events of every station. An `after_event_id` of an
  older version still works. A page token of `ListTransactions` does not.
- A command that the version of the station does not have gives
  `FAILED_PRECONDITION`. Before, it gave `UNAVAILABLE`.

### Features

- The engine translates each command to the version of the station. It refuses a
  field or a value that the version does not have, and never sends a message that
  means something else. On OCPP 1.6, the reset type `Immediate` is an alias of
  `Soft`.
- The CSMS can send `PublishFirmware` and `UnpublishFirmware` to a Local
  Controller of OCPP 2.0.1 or 2.1, and `NotifyWebPaymentStarted` to a station of
  OCPP 2.1. The Command API has every message that the CSMS starts.
- The engine answers `PublishFirmwareStatusNotification` of OCPP 2.0.1 and 2.1,
  with which a Local Controller reports the progress of `PublishFirmware`, and the
  event stream has it. Before, the answer was CALLERROR `NotSupported`.
- The answer of a command has the CALL and the CALLRESULT as they went over the
  wire, and the names of the fields that the translation left out.
- Migration 0013 adds an index for the one event stream. The stored events do not
  change.

## [v0.5.0] - 2026-12-28

### ⚠ BREAKING CHANGES

- `/openapi.json` is OpenAPI 3.1, and no longer OpenAPI 2.0. The operation ids,
  the tags and the schemas have new names, so a client that is generated from the
  document gets new names too. The REST API does not change.

### Features

- The OpenAPI document of [ocppapi](https://github.com/evcorehq/ocppapi) v0.5.0
  gives each operation its own id, for example `ocpp16_Reset`. If the operation
  has an MCP tool, the id is the name of that tool. The document also states the
  API token, the required fields and the errors.
  <https://evcorehq.github.io/ocppapi/> shows the REST API, the gRPC APIs, the
  gateway queue and the MCP tools.

### Build System

- `scripts/release.sh` stops when the Full tests workflow did not pass for the
  files that it releases. The template for new repositories has the same check.
- The workflow Weekly is now Full tests, and Weekly Security is now Security. The
  template for new repositories has the new names too.
- The Release workflow replaces a file that a failed upload left in the GitHub
  release. In v0.4.1 such a file stopped the workflow before the Helm chart.
- The new workflow Helm chart publishes the chart of a release. The Release
  workflow calls it, and a maintainer can start it by hand:
  `gh workflow run helm-chart.yml -f tag=vX.Y.Z`.

## [v0.4.1] - 2026-12-28

This release fixes a security problem of v0.4.0 and earlier with stations of OCPP
1.6: see Bug Fixes. The programs, packages and images are built with Go 1.26.12,
which fixes known vulnerabilities of the Go standard library. The API and the
settings do not change.

### Bug Fixes

- A command that sets a lower `SecurityProfile` on a station of OCPP 1.6 no
  longer changes who may connect. With profile 0, anyone could connect as that
  station without a password, until the station answered.
- Migration 0012 ends the changes to a lower `SecurityProfile` that an earlier
  version stored. It can't find a station that already connected with the lower
  profile. If your CSMS ever sent a lower `SecurityProfile`, check the security
  profile and the password of that station.

### Build System

- CI and the Weekly workflow run the tests on one Go version: the version in
  `go.mod`, which also builds the release. The template for new repositories
  uses the latest stable Go.
- CI runs the short checks in one job. The Weekly workflow runs on Sundays and on
  `release/` branches, not on each merge to `main`. The Dependency Review
  workflow is removed; `govulncheck` still checks each pull request.
- CI and the release build use Go 1.26.12, the latest patch of Go 1.26. They used
  1.26.0, without the fixes of the patches after it. The minimum version for
  modules that depend on this one stays 1.26.0.
- The demo (`compose.demo.yaml`) runs `tcsms`, which replaces `reference-csms`.
  Stop the old demo with `docker compose down --remove-orphans` first. The tables
  are now in the schema `tcsms`: start with an empty database, or run
  `ALTER SCHEMA reference_csms RENAME TO tcsms;`.

## [v0.4.0] - 2026-12-28

### ⚠ BREAKING CHANGES

- The packages `session16`, `session201` and `session21` are gone. Use the new
  package `session`.
- The package `registry` is now in ocppcore: import
  `github.com/evcorehq/ocppcore/registry` (ADR 0042).
- `Save` of `postgres.Sessions` returns the saved session with its new
  `Revision`, and `ocppcore.ErrConflict` when another writer saved it first.
  Migration 0010 adds the column.
- The core and the gateway need a queue server, Redis or Valkey, in
  `OCPP_QUEUE_URL`. PostgreSQL carries the queue no longer (ADR 0043), and the
  gateway no longer needs a database. Migration 0011 deletes the old queue
  tables. Stop both programs before the upgrade, then start both.
- The packages `queue` of ocpp-gateway are gone. `link.Hub` and `link.Server`
  take an `ocppqueue.Queue`, the hub needs a `link.Nodes` store and the server
  a `link.Replies`. `Hub.Run` reports a `link.Failure`. `link.Server.Lock` is
  now `link.Server.Post`.

### Features

- Add a Helm chart, `charts/ocpp`, with the core, the gateway, Valkey,
  PostgreSQL and, as an option, ocpp-proxy. Each release puts it on
  `oci://ghcr.io/evcorehq/charts/ocpp`.
- Add `compose.proxy.yaml`, which puts ocpp-proxy between the stations and the
  engine.
- Add `docs/install.md`: the parts of an install, and how a CSMS, a test bench
  or an energy management system uses the engine.
- The Linux packages run a Valkey or Redis server for the engine as the service
  `ocpp-queue`, on a Unix socket. An upgrade adds `OCPP_QUEUE_URL` to the
  settings. Install Valkey or Redis before the upgrade. `OCPP_QUEUE_URL` also
  takes a `unix://` address.
- Add the package `session`, which runs the OCPP-J sessions of the stations for
  every OCPP version, with the rules of the package `engine` of ocppcore
  (ADR 0042). It imports no database.
- Add the gRPC adapters of each OCPP version under `grpc16`, `grpc201` and
  `grpc21`, with the packages `command`, `data`, `events` and `decider`. They
  come from the packages `grpc` of ocpp16, ocpp201 and ocpp21 without a change
  in behaviour (ADR 0042).
- `examples/csms16` and `examples/csms201`: a whole CSMS in one process, without
  a database. They come from ocpp16 and ocpp201.

### Bug Fixes

- A command for a station that is connected with another OCPP version than the
  one of the API fails at once with Unavailable. It was sent, and the station
  could not read it.
- A fault in a frame that got its answer is logged, and the queue does not
  deliver the frame again.
- A command gets its answer when another core instance than the one with the
  request takes the frame of the station. It got no answer.

### Build System

- The core uses `github.com/evcorehq/ocppgateway` and
  `github.com/evcorehq/ocppws`, the new names of `ocpp-gateway` and `ocppj-ws`.
  The program, the image and the service keep the name `ocpp-gateway`.

### Documentation

- Each package has a README with its overview, its examples if it has any, and an
  index. `make readmes` writes them from the Go doc comments, and CI checks
  them. The repository template has the same.
- More examples run in the documentation.
- Package `postgres` tells how to open the stores and names those of OCPP 2.0.1
  and 2.1. Package `postgres/gen` has a package comment.

## [v0.3.0] - 2026-12-28

### Features

- Add the packages `session16`, `session201` and `session21`, which run the
  OCPP-J session of a connection. They come from the packages `session` of
  ocpp16, ocpp201 and ocpp21 without a change in behaviour (ADR 0042). They
  import no database.
- The core passes the ISO 15118 messages of an OCPP 2.0.1 station to the
  Decider: the contract certificate in Authorize, Get15118EVCertificate,
  GetCertificateStatus, NotifyEVChargingNeeds and NotifyEVChargingSchedule. A
  Decider of OCPP 2.0.1 must serve the new methods.

### Bug Fixes

- An OCPP 2.1 station that asks for a contract certificate gets the status
  Failed when the Decider gives no answer (ADR 0017), and no CALLERROR.

### Build System

- Dependabot looks for new versions on the first day of every other month, at
  00:00 UTC, and no longer every Monday. The repository template has the
  same schedule.

## [v0.2.0] - 2026-12-26

### ⚠ BREAKING CHANGES

- Every row of a station has the id of its operator (ADR 0040). Migration 0009
  gives the existing ones to the operator `default`. The gateway and the core
  need this version together: stop both, then start both.
- The constructors of `postgres` take the id of the operator:
  `NewStations(database, operator.DefaultID)`.
- `apiserver.New` takes the `Services` and an `Access`, which finds the services
  that a token gives. `OneToken` is the `Access` for one token.
- `link.Hub` takes the messages from the queue and passes each one to the
  `link.Server` of its operator. `Run`, `CheckNodes` and `Telemetry` moved
  from `Server` to `Hub`.

### Features

- One engine can serve several operators (ADR 0040), so two operators can both
  have a station `CP001`. Each operator has a subdomain, an API token and a
  Decider of its own, and gets only its own stations and events. A
  self-hosted engine uses the operator `default` and needs no new setting.
- The Administration API creates, renames, lists and deletes operators, sets
  their Decider and replaces their token. Only `OCPP_API_TOKEN` may do so.
- Package `operator` has the operators, and makes a slug from a name.
- Traces and logs name the operator of a station.
- The Events API of OCPP 2.1 sends `CallRefused` for each CALL that the core
  refuses, as those of OCPP 1.6 and 2.0.1 (ADR 0036).

### Bug Fixes

- The Command API of OCPP 2.1 refuses a SetDERControlRequest with `isDefault`
  false for `EnterService` or `Gradients`, with InvalidArgument. These exist
  only as default controls, so a CSMS must not send it (R04.FR.14).

### Build System

- A release tag needs a signature from the maintainer again (ADR 0041).
- `scripts/annotate-go-diagnostics.sh` also works with bash 3.2, the version of
  macOS. Its tests failed there, so `scripts/release.sh` stopped before the tag.

## [v0.1.0] - 2026-12-26

The first release. The engine serves OCPP 1.6, 2.0.1 and 2.1. The breaking
changes are for projects that pinned an earlier commit.

### ⚠ BREAKING CHANGES

- The generated package `postgres/gen` follows the tables of migration 0008:
  the parameters and rows of a transaction, a connector status and a meter
  value changed. Use the stores of `postgres`, not the generated code.
- The APIs need a token (ADR 0034). `OCPP_API_TOKEN` is required, and each
  request sends it as `Authorization: Bearer <token>`, in gRPC, REST and MCP.
  `apiserver.New` takes the token and a function that registers the services,
  and makes the gRPC server itself.
- The core refuses a station that is not in the registry: create it first,
  with the Administration API. `link.Server.AdmitUnknown` is gone.
- `registry.Store` has `Stations`, `Create`, `Update` and `Delete` in place of
  `Save`, and `registry.Station` holds the password hash and the open changes
  of the password and the profile. `registry.Request` holds the client
  certificate. `link.Routes` has the new method
  `Connected`.
- `link.Engine` has the new method `Allows`, which reports whether the version
  allows a station identity.
- `link.Server.Run` passes the context of the message to its report function,
  and `apiserver.New` takes an `apiserver.Telemetry`.
- `settings.Core.TelemetryEndpoint` is a `*url.URL`. The core refuses to start
  when `OCPP_TELEMETRY_ENDPOINT` is not an http or https URL.
- golang-migrate runs the migrations (ADR 0031). Package `migrate` and
  `migrations.Source` are gone; `migrations.Up` stays. The version is now in
  the tables `migration_ocpp` and `migration_queue`, not in
  `schema_migration`. A database made by an earlier version must be deleted
  and created again. After a failed migration the core refuses to start
  until an operator repairs the version: see "Migrations" in the README.

### Features

- Smart charging for OCPP 2.0.1. The Command API sends ClearChargingProfile,
  GetChargingProfiles, GetCompositeSchedule and SetChargingProfile, and the core
  answers ClearedChargingLimit, NotifyChargingLimit and ReportChargingProfiles,
  which come through the Events API. The core keeps no charging profile.
- The core reports each CALL of OCPP 1.6 and 2.0.1 that it refuses (ADR 0036).
  The Events API sends `CallRefused` with the payload as the station sent it,
  so the CSMS can find what a message reported that the station then discards.
  The log line "call refused" names the station, the Action, the field and the
  rule, without the payload.
- ADR 0037: OpenTelemetry carries the traces, metrics and logs of the core and
  the gateway, through `OCPP_TELEMETRY_ENDPOINT`. The core goes on with the
  trace of the gateway and of the CSMS, and sends its own to the Decider. It
  records the wait in the queue, the queries, the API requests and the Decider
  calls. The log line "decider gave no answer" shows each call that the CSMS
  did not answer, also when the station got a fallback.
- Each CALL of a station and each command of the CSMS has a span, a series in
  the metric `ocpp.core.message.duration` and a debug line "message handled",
  in OCPP 1.6, 2.0.1 and 2.1 (ADR 0037). The trace of an answer links to the
  trace of its command. The log line "command not answered" says why a command
  failed. "call refused" now covers OCPP 2.1. A SEND message of OCPP 2.1 is
  recorded in the same way.
- `OCPP_TELEMETRY_PAYLOADS=true` adds the payloads, with their idTags, and the
  arguments of the queries to the traces of the core (ADR 0038). Passwords,
  tokens and keys show as `***`. It is off by default.
- `compose.telemetry.yaml` adds a collector and Grafana to the compose file.
  [docs/telemetry.md](docs/telemetry.md) is the guide for the operator.
- Linux packages (ADR 0035). A release has a `.deb` and an `.rpm` with the core
  and the gateway as systemd services. With PostgreSQL 19 on the same host, the
  install creates the database, makes an API token and starts the engine. A
  release also has archives for Linux, macOS and Windows, and container images
  on ghcr.io.
- OCPP 2.0.1. The core picks the engine of a station by its subprotocol, and
  serves the OCPP 2.0.1 Command, Data and Events services in gRPC, REST and
  MCP. The Decider of the CSMS answers for both versions at one address.
  `postgres.Store201` and `postgres.EventLog201` keep the state and the events
  in the tables of the shared data model (ADR 0027). Migration 0008 adds the
  device model and the events of a transaction. `DeleteStation` takes the
  personal data out of them, and removes the device model.
- OCPP 2.1, with the messages of every certification profile. The core serves
  the OCPP 2.1 Command, Data and Events services, and asks the Decider of the
  CSMS for this version too. `postgres.Store21` and `postgres.EventLog21` use
  the tables of OCPP 2.0.1. The rules for the password, the certificate and
  the registration status are those of OCPP 2.0.1. A CALLRESULT that breaks
  the spec gets a CALLRESULTERROR. A SEND message (NotifyPeriodicEventStream)
  is an event of the Events API; the core logs and drops one that breaks the
  spec. A password in SetNetworkProfile takes effect when the station connects
  with it (B09.FR.18). `DeleteStation` also takes the names and addresses of
  settlements out of the events.
- The core closes the connection of an OCPP 2.0.1 station with security
  profile 3 whose BootNotificationRequest holds another serial number than its
  certificate (Part 2, B01.FR.11 and B01.FR.12). A version engine closes a
  connection with the new error `link.ErrRefused`.
- The core sends no command to a station of OCPP 2.0.1 that it answered
  Rejected (Part 2, B03.FR.03), and starts or stops no transaction in status
  Pending (B02.FR.05). The Command API answers FailedPrecondition, HTTP 400 in
  REST.
- A station that offers OCPP 2.0.1 with an identity that this version does not
  allow gets HTTP 404 (Part 4, sections 3.1.1 and 3.2). Before, it got a
  connection without answers.
- Passwords of OCPP 2.0.1: `CreateStation` and `SetAuthorizationKey` take
  `basic_auth_password`, a text of 16 to 64 characters (Part 2, A00.FR.205).
  A SetVariablesRequest of `SecurityCtrlr.BasicAuthPassword` changes the
  password, and a SetNetworkProfileRequest with a higher security profile
  changes the profile (A01 and A05).
- Certificate renewal of OCPP 1.6 (Security Whitepaper, use cases A02 and
  A03). The Command service, REST and MCP send CertificateSigned and
  ExtendedTriggerMessage. SignCertificate goes to the CSMS through the Decider
  API; without an answer the engine sends Rejected. The engine signs nothing.
- The Command service, REST and MCP send the operations of the Smart Charging
  profile: ClearChargingProfile, GetCompositeSchedule and SetChargingProfile.
  The engine checks the rules of the Central System and stores no charging
  profile.
- `OCPP_API_TLS_CERT_FILE` and `OCPP_API_TLS_KEY_FILE` serve the APIs with TLS
  (ADR 0034). `apiserver.TLSConfig` is the configuration of the listener.
- DeleteStation is a soft delete (ADR 0033): the transactions, the meter values
  and the events of the station stay, under a random pseudonym and without
  personal data. Migration `0006_station_deleted`.
- `compose.yaml` starts the core, a gateway and PostgreSQL with one command
  (ADR 0004). `compose.demo.yaml` adds the reference CSMS.
- Serve REST and MCP on the API address, next to gRPC: REST under `/v1/`, the
  OpenAPI document at `/openapi.json`, and an MCP server at `/mcp` with one
  tool for each operation of the Administration, Command and Data APIs. The
  new package `apiserver` holds the server.
- Serve the Data API of OCPP 1.6 from PostgreSQL: what each Charge Point
  reported last, and its transactions. `postgres.Store16` has the new method
  `Transactions`.
- Serve the Administration API: new package `admin`. It creates, lists and
  deletes stations and sets their password and security profile. Migration
  `0005_station_credentials` stores them, the password as a salted hash.
- Check the password and the security profile of each connection, for security
  profiles 0 to 3 (OCPP 1.6 Security Whitepaper, A00).
- Security profile 3: a station has a certificate subject, its serial number
  and the organization that owns it, and the client certificate must hold
  both (A00.FR.404 and A00.FR.405). `CreateStation` and
  `SetCertificateSubject` set it. Migration `0007_station_certificate_subject`
  stores it. A change to profile 3 without it is refused.
- A ChangeConfiguration.req of `AuthorizationKey` or `SecurityProfile` changes
  the credentials in the registry when the station accepts it (A01, A05).
- The Command service sends DeleteCertificate, GetInstalledCertificateIds,
  GetLog, InstallCertificate and SignedUpdateFirmware, and the Events API
  carries the security messages of the stations.
- A CALL that breaks OCPP-J gets a CALLERROR when its message ID can be read.
- `link.Server.Remove` closes the connection of a station and deletes it.
- The Command service sends CancelReservation, GetDiagnostics,
  GetLocalListVersion, ReserveNow, SendLocalList, TriggerMessage and
  UpdateFirmware. The core answers DiagnosticsStatusNotification and
  FirmwareStatusNotification, and the Events API carries them.
- Serve the OCPP 1.6 Events API. A store saves each event in the same
  transaction as its change, in the new table `event` (migration
  `0004_event`), and `postgres.EventLog16` reads them in order. A CSMS that
  subscribes again goes on after the last event it handled, also after a
  restart. The connections of a station give events too. The engine
  keeps every event.
- `link.Engine.Closed` takes a `link.Closure`: the close code and reason. The
  server now ends the session in the engine before it marks the connection
  closed, so a failed `Closed` is applied again. This breaks an `Engine`
  written for the old signature.
- `postgres.Store16.SaveChargePoint` and `SaveTransaction` take
  `events.Record` values, an event with its time of receipt, in place of
  `events.Event`. This breaks their callers.

- Keep the station registry, the last connection of each station and the
  OCPP-J sessions in PostgreSQL (ADR 0012). Add package `postgres` with the
  stores `Stations`, `Connections` and `Sessions`, and the migration
  `0002_station_session`. A core that restarts still knows its stations and
  can send them a command before they send a frame. sqlc generates the Go
  code of the queries (ADR 0020).

- Keep the OCPP 1.6 Charge Points and transactions in PostgreSQL. Add
  `postgres.Store16`, the store port of the OCPP 1.6 engine, and the
  migration `0003_station_state`. A transaction that one core started can
  be stopped after a restart, and a transactionId is never given twice.

- The core program composes the engine. `cmd/ocpp` runs the queue's
  migrations after its own, takes the gateway contract from the PostgreSQL
  queue with four receivers, checks the gateway nodes every 10 seconds
  (ADR 0030 section 5), and passes `ocpp1.6` connections to the OCPP 1.6
  engine: `session.Runner` with `dispatch`, and the Decider client when
  `OCPP_DECIDER_ADDRESS` is set. It serves the OCPP 1.6 Command service and
  the gRPC health service on the API address. A command to a station
  without an open connection fails at once with Unavailable; no answer in
  time gives DeadlineExceeded. A frame that is not OCPP-J is logged and
  dropped. `ocpp healthcheck` checks a running core; the image runs it as
  its `HEALTHCHECK`. A set `OCPP_QUEUE_URL` stops the start, since NATS
  JetStream and Kafka come later.

- Add package `link`, the core side of the gateway contract (ADR 0030).
  `Server` takes Connect, Frame and Closed from the core end of the queue
  port, acknowledges each handled message and releases a failed one.
  Connect: the station registry decides (404 when unknown, OCPP-J 1.6
  section 3.2), then the first subprotocol the station offered that the
  core serves picks the version `Engine`; an empty subprotocol tells the
  gateway to close. The newest connection of a station wins (ADR 0013):
  the latest Connect in queue order takes over. A Frame passes to the
  engine as a `Frame` with its time of receipt; a Frame or Closed of an
  unknown connection rebuilds its route from the envelope. Engines send
  with `Server.Send`. `Server.CheckNodes` ends the connections of a gateway
  node whose heartbeat stopped or that restarted. `Routes` keeps the last
  connection of each station as a `Link`, open or closed, so a late message
  of a closed connection never opens it again; `MemoryRoutes` is the
  in-memory store.
  `ErrOffline` reports a station with no open connection, and
  `ErrBadMessage` a gateway message that breaks the contract.
- Add the core program `cmd/ocpp`: it reads the settings, runs the
  migrations and waits for a signal to stop. Add its `Dockerfile`.
- Add package `settings`: the core settings from the `OCPP_*` environment
  variables, with `ErrMissing` and `ErrInvalid`.
- Add package `migrations` with the first migration of the core:
  `station`, keyed by the identity in lower case.
- Add package `registry`: `Station`, the `Store` port, `ErrUnknownStation`
  and the in-memory store `Memory`. Identities compare without regard to
  case.

### Build System

- A release tag needs no signature for now (ADR 0039).
- Add bats tests of the release scripts (`scripts/*.bats`, from the shared
  template), the `make test-scripts` target and the CI job "Script tests",
  which the required checks now include.
- Add the shared tooling of the evcore Go repositories: CI (lint, tests with
  the race detector, API diff), Makefile, release script, docs layout,
  AGENTS.md and the license files.
- Restore the Dependency Review workflow: it checks the dependencies a pull
  request adds or changes, now that the dependency graph is on.
- Dependabot also checks the base images in the `Dockerfile` every Monday at
  12:00 UTC.
- Adopt the testing policy in [docs/testing.md](docs/testing.md): each test
  file has one level (unit, functional or integration) set by its name and
  build constraint. The PostgreSQL tests become integration tests on
  PostgreSQL 19 in Testcontainers, through `testdb` of
  `github.com/evcorehq/testkit` (ADR 0029), each on its own database; the
  `postgres` build tag, `make test-postgres` and the "PostgreSQL 19 tests"
  CI job are gone. CI runs every level under `-race` and holds each package
  to 70% coverage (`cmd/*` 50%). New `make` targets: `check`, `test-unit`,
  `test-functional`, `test-integration`, `test-coverage-html`,
  `lint-levels`; `make test-all` is gone. New `migrations.Up`, the function
  the core and the tests migrate with. The tooling template follows.
  ([#9](https://github.com/evcorehq/ocpp/pull/9))

### Documentation

- Mark the recovery rules of ADR 0030 as decided: the gateway keeps station
  sockets while the core is away, buffers their frames and replays them.
- Add the engine design (`docs/design.md`) and its architecture decision
  records 0001 to 0028 (`docs/adr/`). ADR 0027 (one shared data model for
  every OCPP version, owned by the core) and ADR 0028 (setting
  `OCPP_GATEWAY_ID`) are accepted. The default API address is `:8080`, and
  the station address of the gateway is `:9000`. OCPP 1.6 station identities
  compare without regard to case, as in OCPP 2.0.1 and 2.1.
- Add ADR 0030, the gateway link, as a Proposal: the changes to the gateway
  contract, the recovery rules while the core or the queue is away, the node
  heartbeat, the queue semantics, the gateway shutdown and the mapping to
  ocppj-ws. `docs/design.md` follows it.
- ADR 0030: Frame carries `received_at`, the time the gateway read the
  frame. The core uses it as the time of receipt (OCPP 1.6 section 6.47) and
  as the receive time of events, so a frame replayed after a core restart
  keeps its real time.
