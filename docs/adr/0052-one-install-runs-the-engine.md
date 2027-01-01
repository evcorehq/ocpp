# 0052. The install of the package ocpp runs the engine

- Status: Accepted, changed by [0053](0053-package-evcore-ocpp.md): the package is
  `evcore-ocpp`, and the command is `ocpp-ctl reconfigure`
- Date: 2027-01-01
- Changes: [ADR 0046](0046-two-linux-packages.md)

## Context

The maintainer set the goal for a Linux server on 2027-01-01: after the install
of one file, `ocpp.deb`, the engine is ready for stations. The settings are in
one file that the operator can change, and a command applies them.

ADR 0046 needs two files, and the engine needs Valkey.
[ADR 0049](0049-small-install-in-one-program.md) takes away Valkey, and leaves
PostgreSQL. `dpkg -i` installs no dependencies. The maintainer chose the
PostgreSQL of the distribution, and not a copy of it in the package.

## Decision

- A new install of `ocpp` is a small install: `OCPP_QUEUE_URL` is `memory://` in
  the settings of the package.
- `ocpp` recommends PostgreSQL 16 or later. `apt` and `dnf` install what a package
  recommends, so `apt install ./ocpp.deb` is enough on an empty host. It is not a
  hard dependency, because the database can be on another host.
- The install runs `ocpp-setup` at its end, when PostgreSQL is ready. That is a
  trigger of dpkg, and the scriptlet `%posttrans` of rpm.
- Without PostgreSQL, the install works and says what to do. On Debian and
  Ubuntu, `ocpp-setup` then runs by itself when PostgreSQL is installed.
- `ocpp-setup` is the command that applies `/etc/ocpp/ocpp.env` after a change. By
  the queue URL, it runs one service, or also the gateway and the queue as
  services of their own.
- The install sets up a host once. After that, no upgrade and no change of
  PostgreSQL starts a service that the operator stopped.
- `ocpp-server` stays, for a host that wants PostgreSQL as a hard dependency. It
  no longer needs Valkey.
- A package that runs the engine with services of its own has the file
  `/usr/share/ocpp/managed`, with one line that says so. Then the install of
  `ocpp` starts nothing, and `ocpp-setup` prints that line.

## Consequences

- `dpkg -i ocpp.deb` gives a running engine on a host with PostgreSQL 16 or later.
- An upgrade changes no settings. So an install with Valkey stays a large install,
  with its three services, until the operator changes `OCPP_QUEUE_URL`.
- Settings so old that they have no `OCPP_QUEUE_URL` become a small install.
- The core can listen on a port below 1024, and open as many files as the gateway
  could, because it has the connections of the stations in a small install.
- Enterprise Linux 9 has PostgreSQL 16 as a module. Without
  `dnf module enable postgresql:16`, the install leaves PostgreSQL out.
- An upgrade or a restart of a small install makes every station connect again
  (ADR 0049).
