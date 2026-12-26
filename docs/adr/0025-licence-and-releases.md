# 0025. Licence and releases

- Status: Accepted, changed by [0039](0039-unsigned-release-tags.md) until
  [0041](0041-signed-release-tags.md)
- Date: 2026-12-19

## Context

The engine and the primitive libraries are open source, and must stay easy to
adopt. Releases must be traceable to the maintainer.

## Decision

- MIT licence plus a CLA, holder Alexis Sánchez, in every repository.
- No `/vN` suffix in module paths.
- Release tags are signed and annotated, made by the maintainer. The release
  workflow verifies the tag signature against the maintainer's public GPG keys.

## Consequences

- Until a piece reaches v1.0.0, repositories pin each other by commit, so M0
  needs no tag.
- Every repository carries LICENSE, CLA.md and a release script from the shared
  tooling template.
