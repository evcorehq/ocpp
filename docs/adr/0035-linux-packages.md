# 0035. One Linux package holds the core and the gateway

- Status: Accepted, changed by [0046](0046-two-linux-packages.md): a second
  package has PostgreSQL and the queue server as dependencies
- Date: 2026-12-25

## Context

To run the engine, a person had to build two programs from two repositories,
write the settings and start both. The goal is one command, such as
`dpkg -i ocpp.deb`, after which stations can connect.

The core and the gateway stay two programs
([ADR 0009](0009-gateway-apart-from-core.md)), and both need PostgreSQL
([ADR 0045](0045-postgresql-16-or-later.md)).

## Decision

GoReleaser builds the files of a release from a tag of this repository
([ADR 0025](0025-licence-and-releases.md)):

- a `.deb` and an `.rpm`, for amd64 and arm64;
- archives with both programs, for Linux, macOS and Windows;
- one container image for each program, on ghcr.io.

The packages follow these rules:

- **One package, two services.** The package `ocpp` holds the core and the
  gateway, as the systemd services `ocpp` and `ocpp-gateway`. They run as the
  system user `ocpp`.
- **The gateway version is in `go.mod`.** A `tool` line pins the gateway
  program. So the program and the packages that the core imports always have
  the same version.
- **The queue is a service of the package, with the server of the host.** The
  service `ocpp-queue` runs the Valkey or Redis program of the distribution for
  the engine only, on a Unix socket that no other user can open. So the settings
  that the queue needs (ADR 0043) never change a server that serves other
  programs, and no password is necessary. The package recommends Valkey or Redis.
- **PostgreSQL is not in the package, and not a dependency.** `dpkg -i` does
  not install dependencies, and the database can be on another host. The
  package only suggests it.
- **The install does the rest.** When PostgreSQL runs on the host,
  `ocpp-setup` creates the role and the database `ocpp`, and starts the
  services. The local socket needs no password. Without PostgreSQL the install
  succeeds and says what to do.
- **Safe defaults.** The install makes a random API token. The API listens on
  this host only, because it has no TLS yet
  ([ADR 0034](0034-api-token-over-tls.md)). The gateway does not get the token.
- **Data stays.** A removal keeps the settings, and a purge deletes them. The
  package never deletes the database.

The settings stay the closed list of
[ADR 0022](0022-closed-settings-list.md). `/etc/ocpp/ocpp.env` only gives them
values.

## Alternatives

- PostgreSQL inside the package, as GitLab does. It needs no other install, but
  each PostgreSQL security fix then needs a release of the engine, and a new
  major version needs a migration tool of our own.
- One package for each program. That suits a gateway on its own host, but takes
  two installs for the common case. The images and the archives serve the
  other case.
- The release files of the gateway in its own repository. Two tags would then
  have to match.

## Consequences

- An upgrade of the package restarts the gateway too, so the stations connect
  again. Containers can still upgrade the core alone.
- To ship a new gateway, change its version in `go.mod`.
- CI installs, upgrades and removes each package in a container with systemd
  and PostgreSQL, and connects a station.
- The packages have no signature of their own. cosign signs the checksums.
