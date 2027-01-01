# 0046. Two Linux packages: ocpp and ocpp-server

- Status: Accepted, changed by [0052](0052-one-install-runs-the-engine.md): the
  install of `ocpp` runs the engine, and Valkey is only for a large install
- Date: 2027-01-01
- Changes: [ADR 0035](0035-linux-packages.md)

## Context

ADR 0035 has one package, `ocpp`, that only recommends Valkey and suggests
PostgreSQL. So an operator installs both servers first, and the order matters:
when PostgreSQL comes later, `ocpp-setup` must run again.

Two kinds of host need the engine. One runs everything. The other uses a database
and a queue that somebody else operates, and must not get servers of its own.
One package cannot have the right dependencies for both.

## Decision

- **`ocpp`** holds the core, the gateway, the settings and the systemd services.
  It depends on no server. A new install starts nothing, and says what to do
  next.
- **`ocpp-server`** has no files. It depends on `ocpp`, on PostgreSQL 16 or later
  and on Valkey, all from the distribution. On Debian, Redis also serves. Its
  install runs `ocpp-setup`, which creates the database and starts the services.
- On Red Hat, the install of `ocpp-server` also creates the PostgreSQL cluster
  and starts the server, because the distribution does neither. It never changes
  a cluster that exists.
- The service `ocpp-queue` and `ocpp-setup` stay in `ocpp`. So an upgrade from a
  version with one package keeps its queue, with or without `ocpp-server`.
- The Release workflow starts the workflows of `evcorehq/packages` (apt and dnf)
  and `evcorehq/homebrew-tap`, which publish the new version. It uses the secret
  `PACKAGES_TOKEN`, a token that can only run workflows in these two
  repositories. Both also look for a new release once a day, so an expired token
  delays an update and does not stop it.

## Consequences

- One command installs a complete engine on a clean host.
- A package manager configures the dependencies first, so PostgreSQL runs before
  `ocpp-setup` needs it.
- `dpkg -i ocpp.deb` on a host with PostgreSQL no longer creates the database.
  Install `ocpp-server` too, or run `sudo ocpp-setup`.
- The removal of `ocpp-server` stops nothing. The services belong to `ocpp`.
- CI tests the `.rpm` files on a virtual machine with SELinux on.
- Only the `.deb` of `ocpp` suggests `ocpp-server`. rpm also orders an install by
  its suggestions, so a suggestion can put `ocpp-server` before `ocpp`.
- With SELinux on, the queue server runs in the domain of a general service, not
  in the smaller domain `redis_t`. The package has no SELinux module for that.
  SELinux logs one denial of `nnp_transition` when the queue starts.
