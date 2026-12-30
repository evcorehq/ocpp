# 0034. An API token over TLS proves who the CSMS is

- Status: Accepted
- Date: 2026-12-25

## Context

The core serves the Administration, Command, Data and Events APIs on one
address. Until now it answered every client that could reach that address. Such
a client can create a station, read its password, reset it, or read the idTags
of the drivers. A private network was the only protection.

[ADR 0022](0022-closed-settings-list.md) closes the list of settings, and a new
setting needs a new ADR.

## Decision

The CSMS sends one secret token with each request, as
`Authorization: Bearer <token>` (RFC 6750). The core refuses a request without
it: status `UNAUTHENTICATED` in gRPC, and 401 in REST and MCP. The OpenAPI
document needs it too.

Only the gRPC health check needs no token. It says that the core serves, and
nothing about a station.

| Setting         | Environment variable     | Program | Required |
| --------------- | ------------------------ | ------- | -------- |
| API token       | `OCPP_API_TOKEN`         | Core    | Yes      |
| API certificate | `OCPP_API_TLS_CERT_FILE` | Core    | No       |
| API key         | `OCPP_API_TLS_KEY_FILE`  | Core    | No       |

- The token has at least 32 visible ASCII characters. The core does not start
  without one, so nobody runs an open API by accident.
- The certificate and the key turn on TLS for gRPC, REST and MCP. The core
  refuses to start when only one of the two is set. It reads the files again at
  each handshake, so a renewed certificate needs no restart.
- Without them the core starts and logs a warning, because the token then
  crosses the network in clear text. That is for one host, a private network,
  or a proxy in front that ends the TLS.

## Alternatives

- Client certificates (mTLS). They are stronger, but each CSMS then needs its
  own certificate and a CA, and a browser or an AI agent can hardly use them.
- OAuth 2.0 access tokens. They need an authorization server, which the engine
  does not have.

## Consequences

- Install has two required settings: the database URL and the API token.
- Every client with the token can do everything. The engine has no users and no
  roles: they belong to the CSMS.
- To change the token, the operator restarts the core and the CSMS with the new
  one.
- `ocpp healthcheck` trusts exactly the certificate in
  `OCPP_API_TLS_CERT_FILE`, so it also works with a private CA.
- The link to the Decider does not change: the core is the client there, and it
  has no token and no TLS yet.
