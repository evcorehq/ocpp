# ADR 0014: APIs defined in proto: gRPC and REST

- **Status:** Accepted
- **Date:** 2026-12-19

## Context

CSMS teams use many languages. They need typed clients, and some need plain
HTTP.

## Decision

D5: every API of the engine is defined in proto, in evcorehq/ocppapi, and served
as gRPC and as REST through grpc-gateway.

The APIs are: Administration (shared); Command, Events, Data and Decider per
version; and the gateway contract.

## Consequences

- The generated Go code is committed in ocppapi. CI checks that it is up to
  date, and runs buf lint and buf breaking.
- The reference CSMS imports only ocppapi. That proves the API is enough to
  build a CSMS.
- The MCP tools of [ADR 0024](0024-ai-first.md) are generated from the same
  protos.
