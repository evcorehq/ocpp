# ADR 0024: AI first: agents can build and operate the engine

- **Status:** Accepted
- **Date:** 2026-12-20

## Context

The maintainer set "ai first" as part of the stack on 2026-12-20. Coding agents
build much of the engine, and CSMS operators will drive it through agents.

## Decision

- Build: every repository has an AGENTS.md. Godoc and examples are written so
  that a coding agent can use them without help.
- Operate: from M2, an MCP server exposes the Command, Data and Administration
  APIs as tools. Its tool definitions are generated from the protos in ocppapi,
  so the API and the tools cannot drift apart. The core serves it next to gRPC
  and REST.
- The engine holds no AI reasoning. An agent that decides belongs to the CSMS.

## Consequences

- AGENTS.md is part of the tooling template of every repository.
- The API listener address also serves MCP.
- The AI parts of the April 2026 platform plan (tool registry, internal agent,
  decision log) are not part of the engine.
