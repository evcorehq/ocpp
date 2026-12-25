# 0032. The official Go SDK serves MCP

- Status: Proposal
- Date: 2026-12-25

## Context

[ADR 0024](0024-ai-first.md) puts an MCP server on the API address of the core.
[ADR 0021](0021-standard-library-first.md) asks for an ADR before a module from
outside the standard library comes in. The standard library has no MCP server.

The core needs little of MCP: list the tools and call one. But the protocol has
five versions so far. The version of 2026-07-28 has no session and no handshake,
and the older ones start with one. An agent may speak any of them.

## Decision

- [github.com/modelcontextprotocol/go-sdk](https://github.com/modelcontextprotocol/go-sdk),
  the official SDK, serves MCP. It speaks all five versions.
- The endpoint is `/mcp`, over the Streamable HTTP transport, without sessions.
  So any core instance can answer any request.
- Only `internal/apiserver` imports the SDK. The tools come from package `mcp`
  of ocppapi, which generates them from the protos.

## Consequences

- A new version of the protocol is an update of the SDK, not code of our own.
- The SDK adds these modules to the core binary: `google/jsonschema-go`,
  `segmentio/encoding`, `segmentio/asm`, `yosida95/uritemplate`,
  `golang.org/x/oauth2` and `golang.org/x/time`.
- The other way was a server of our own on `net/http`. It would add no module,
  and we would have to follow each protocol version by hand.
