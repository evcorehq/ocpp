# 0001. Record architecture decisions

- Status: Accepted
- Date: 2026-12-20

## Context

The engine is built by several people and agents at once, across eleven
repositories. A decision that lives only in a chat or a plan gets lost, and the
next contributor reopens it. The build plan lists the decisions taken from
2026-11-29 to 2026-12-20 in its Decisions table, and asks M0 to turn them into
records.

## Decision

Every architecture decision of the engine gets one record in `docs/adr/` of this
repository.

- The file name is `NNNN-short-title.md`, numbered in order. A number is never
  reused.
- Each record has the fields Status and Date, and the sections Context, Decision
  and Consequences.
- Status is one of: Proposal, Accepted, Superseded by NNNN. The blank form is
  `0000-template.md`, from the shared tooling template.
- A reading that the maintainer has not confirmed is marked "Proposal" inside
  the record, or the whole record has Status Proposal.
- A record is never rewritten to change a decision. A new record supersedes it,
  and the old one points to the new one.
- A decision that concerns only one piece lives in that piece's repository. This
  directory holds the decisions of the engine as a whole.

## Consequences

- A contributor reads the records before changing an area, and cites them in
  pull requests.
- Changing a principle needs a new record first.
- [README.md](README.md) lists every record. A pull request that adds a record
  also adds its line there.
