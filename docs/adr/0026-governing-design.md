# ADR 0026: The 2026-12-01 design governs the engine

- **Status:** Accepted
- **Date:** 2026-12-19

## Context

Two earlier documents describe the engine: the April 2026 platform architecture
(a wider platform, with an Elixir gateway first and PostgreSQL as event broker),
and the 2026-12-01 design of the OCPP engine (a Go service, hexagonal, with a
gateway contract and a Decider).

## Decision

The 2026-12-01 design governs the engine, as changed by the later records in
this directory. The April architecture stays the vision for the wider platform.

## Consequences

- From the April architecture the engine keeps: the gateway that owns the
  station socket and survives core restarts, PostgreSQL as the default queue,
  and the duplicate connection rule.
- [docs/design.md](../design.md) is the current design. When a record changes
  it, the same pull request updates it.
