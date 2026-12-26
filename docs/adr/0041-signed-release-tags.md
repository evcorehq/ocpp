# 0041. Release tags are signed again

- Status: Accepted
- Date: 2026-12-26

## Context

[ADR 0039](0039-unsigned-release-tags.md) let a release tag have no signature,
because a release could then start from any clone. The maintainer's computer can
sign a tag without a passphrase prompt, so a signature no longer slows down a
release.

## Decision

A release tag is signed and annotated, as [ADR 0025](0025-licence-and-releases.md)
says. `scripts/release.sh` signs the tag. The Release workflow refuses a tag that
has no valid signature from a GPG key of the maintainer.

## Consequences

- The tag proves who made the release.
- A release starts only from a computer that has the maintainer's GPG key.
- The tag `v0.1.0` has no signature and stays as it is.
