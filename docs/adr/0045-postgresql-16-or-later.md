# 0045. PostgreSQL 16 or later

- Status: Accepted
- Date: 2027-01-01
- Changes: [ADR 0018](0018-postgresql-and-in-memory-store.md)

## Context

ADR 0018 chose PostgreSQL 19 as the oldest version. No Linux distribution that
the packages support has it: Ubuntu 24.04 and Enterprise Linux 9 have 16, and
Debian 13 has 17. So an operator had to add the repository of the PostgreSQL
project, and the package `evcore` could not depend on the PostgreSQL of the
distribution.

The engine uses no feature that came after PostgreSQL 16.

## Decision

- PostgreSQL 16 or later is supported.
- No migration and no query uses a feature of a later version.
- The package test installs the PostgreSQL of each distribution.
- The Compose file and the Helm chart keep PostgreSQL 19, because their
  databases exist already and no PostgreSQL reads the data of a later one.

## Consequences

- `apt install postgresql` is enough on Debian 13 and Ubuntu 24.04.
- The security fixes of the database come from the distribution.
- The oldest supported version goes up when the distributions that the packages
  support have a later one.
