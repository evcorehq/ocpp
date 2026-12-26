# 0039. Release tags need no signature for now

- Status: Superseded by [0041](0041-signed-release-tags.md)
- Date: 2026-12-26

## Context

[ADR 0025](0025-licence-and-releases.md) asks for a signed tag. The GPG key is
on one computer, so a release can only start there.

## Decision

A release tag is annotated, and needs no signature for now. When a tag has a
signature, the Release workflow still checks it, and refuses one that is not
from a GPG key of the maintainer.

## Consequences

- A release can start from any clone with write access to the repository.
- A tag alone no longer proves who made it. The write access of GitHub protects
  it. cosign still signs the checksums of each release
  ([ADR 0035](0035-linux-packages.md)), which proves that this repository's
  workflow built the files.
- To ask for signed tags again, a new ADR replaces this one.
