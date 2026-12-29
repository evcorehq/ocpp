# 0015. A Command API per version

- Status: Superseded by [ADR 0044](0044-one-api-for-every-version.md)
- Date: 2026-12-19

## Context

A command such as "start a transaction" has different messages and fields in 1.6
(RemoteStartTransaction) and in 2.x (RequestStartTransaction). One generic API
would hide the spec behind a model of its own.

## Decision

D4: the Command API is version specific and uses the spec's message names. The
same holds for the Events, Data and Decider APIs.

## Consequences

- A CSMS that supports several versions calls one API per version.
- The API teaches the spec, because its names are the spec's names.
- The Administration API is the only API shared by all versions.
