# 0040. One engine can serve several operators

- Status: Accepted
- Date: 2026-12-26

## Context

The engine has no concept of an operator, the company that runs the stations.
A station identity is unique in the whole engine
([ADR 0027](0027-shared-data-model.md)), and one API token gives access to
every station ([ADR 0034](0034-api-token-over-tls.md)).

A hosted service with a free offer needs many small operators in one engine:
an engine and a database for each of them costs too much. Two operators can
use the same station identity, for example `CP001`. Today the second
registration fails. With security profile 0, the stations of both operators
connect as one station, and each new connection closes the other one
([ADR 0013](0013-duplicate-connection-newest-wins.md)).

OCPP-J section 3.1.1 asks a CSMS for at least one endpoint URL, which can be any
`ws` or `wss` URL. The station adds a string to it that identifies the station
uniquely. So each operator can have an endpoint URL of its own.

## Decision

Every station belongs to one operator. A station is known by its operator and
its identity, so an identity is unique per operator.

### An operator

| Value   | Meaning                                                             |
| ------- | ------------------------------------------------------------------- |
| Id      | Names the operator in the API and the database. The engine makes it |
| Name    | The name for people, for example `Energía Sur S.L.`. It can change  |
| Slug    | The form of the name that is valid in a host name: `energia-sur-s-l` |
| Decider | The address of the Decider of the operator's CSMS, or empty         |

- The slug is one label of a host name (RFC 1123 section 2.1): 1 to 63
  lowercase letters, digits and hyphens. It starts and ends with a letter or a
  digit. It has no hyphens at both the third and the fourth place, which are
  for internationalized names (RFC 5891 section 4.2.3.1).
- The engine makes the slug from the name. The request can give another one,
  and must do so when the name has no letter or digit that a slug can hold.
- A slug is unique, and it never changes: the stations of the operator have it
  in their URL.

### The default operator

- The engine always has the operator with the slug `default`. The migrations
  create it, and nobody can delete it.
- A self-hosted engine uses only this operator. It needs no setup and no new
  setting, and its URLs, API requests and token stay as they are.
- `OCPP_API_TOKEN` and `OCPP_DECIDER_ADDRESS` are the token and the Decider of
  the default operator. The core writes the hash of the token and the address
  of the Decider to the database at each start, so every operator is looked up
  in the same way.
- There is no mode without operators. One operator and many operators run the
  same code.

### The URL of a station

The stations of an operator connect to a subdomain that is its slug:
`wss://<slug>.<domain>/<identity>`. The gateway knows the domain from the
setting `OCPP_STATION_DOMAIN`.

| Host name of the request, with the domain `example.com` | Operator      |
| ------------------------------------------------------- | ------------- |
| `energia-sur.example.com`                               | `energia-sur` |
| `unknown.example.com`, or a deeper name                 | None: 404     |
| Any other host name or IP address                       | `default`     |

- Without the setting, every station belongs to the default operator, whatever
  its host name.
- An operator that does not exist gives 404 Not Found, as an unknown station
  does. It never falls back to the default operator.
- The path has no part in it: the identity is its last segment, as before.
- The host name alone decides, so the gateway finds the slug without a query.
  The queue needs it to keep the order of the messages of each station
  ([ADR 0030](0030-gateway-link-recovery-and-contract.md)).

### The certificates

One wildcard certificate cannot serve the subdomains. A station compares the
`commonName` with the host name of the CSMS (OCPP 1.6 Security Whitepaper
A00.FR.308 and A00.FR.412; OCPP 2.0.1 A00.FR.309 and A00.FR.412). The spec
calls a wildcard non-compliant, and a station refuses it unless
`AllowCentralSystemTLSWildcards` (1.6) or `AllowCSMSTLSWildcards` (2.x) allows
it.

- The setting `OCPP_TLS_CERT_DIR` names a folder with a certificate and a key
  for each host name: `<host name>.crt` and `<host name>.key`.
- The gateway picks the certificate by the host name in the TLS handshake
  (SNI, RFC 6066 section 3). Without a match it uses `OCPP_TLS_CERT_FILE`.
- The gateway reads a new or changed file while it runs, so a new operator
  needs no restart.
- Something outside the engine makes the DNS records and the certificates, and
  renews them.

### The APIs

- Each operator has its own API token. The token selects the operator, and the
  requests for stations keep their shape: no request names an operator.
- A client sees only the stations, transactions and events of its operator. A
  station of another operator gives `NOT_FOUND`, the same answer as a station
  that does not exist.
- The Administration API gets calls to create, read, change and delete
  operators, and to replace a token. Only `OCPP_API_TOKEN` may use them.
- The engine makes the token, returns it once and stores only its hash.
- The core looks the token up for each request, so a new token counts at once in
  every instance. An event stream that is already open goes on.
- Each operator can have its own Decider. Without one, its stations get the
  fallback of the spec ([ADR 0017](0017-decider-fallback-per-message.md)).

### The data

- Every table with the data of a station gets the id of the operator, as the
  first part of its key. The migration gives existing rows the default
  operator.
- A store works for one operator, which it gets when it is made. No method of
  a store takes a station without an operator, so a query cannot forget the
  filter.
- The version engines (ocpp16, ocpp201 and ocpp21) do not know operators. The
  core gives them stores and a Decider of one operator.

## Alternatives

- One engine per operator. It isolates best, and it stays possible for an
  operator that wants it. Ten idle engines on one PostgreSQL server used up to
  70 MB of memory, 2 % of a processor core and 4 database connections each,
  which is too much for a free offer with many small operators.
- The operator in the path, for example `/operators/<slug>/<identity>`. One
  certificate then serves everybody. But an operator that moves to an engine of
  its own must change the URL in each station. With a subdomain, only the DNS
  record changes.
- The id of the operator as the subdomain. Nobody can read it, and people set
  the URL of many stations by hand.
- The operator in each API request. Every message of every API would change,
  and a client could ask for the data of another operator.
- An identity that is unique in the whole engine, for example `OPA-CP001`.
  Operators would have to change the identity of installed stations.

## Consequences

- The operators of one engine share its database and its capacity. A fault in
  the separation shows the data of one operator to another, so tests try to
  cross operators through every API, the event streams and the station URL.
- An operator has no limit yet: one busy operator can slow down the others.
  Limits need a decision of their own before the engine serves the public.
- The stations of all operators share the CA certificates in
  `OCPP_STATION_CA_FILE`. On a shared engine, only CAs of the engine's owner
  belong there: the CA of one operator could issue a certificate for a station
  of another (security profile 3).
- The link to the Decider has no TLS and no token (ADR 0034). It needs both
  before an operator runs its Decider outside the network of the engine.
- An operator is not a user account. Users, sign-up and billing stay outside
  the engine ([ADR 0002](0002-pure-ocpp-engine.md)).
- The gateway contract gets a field for the slug, and ocppj-ws gives the
  gateway the host name of the request. ocppj-ws itself knows no operators
  ([ADR 0008](0008-ocppj-ws-transport-only.md)).
- A station that sends no SNI gets the certificate of `OCPP_TLS_CERT_FILE`, and
  can refuse it. The spec does not ask a station for SNI.
- Traces and logs name the operator next to the station.
- `OCPP_STATION_DOMAIN` and `OCPP_TLS_CERT_DIR` join the closed list of
  settings ([ADR 0022](0022-closed-settings-list.md)). Both are optional.
