# 0053. The Linux package is evcore-ocpp, and ocpp-ctl controls it

- Status: Accepted
- Date: 2027-01-02
- Changes: [ADR 0046](0046-two-linux-packages.md) and
  [ADR 0052](0052-one-install-runs-the-engine.md)

## Context

OCPP is the name of a protocol of the Open Charge Alliance (OCA). A package with
only that name can look like a product of the OCA. The name must say who makes
the package, and that it works with OCPP.

On a server, the operator looks for "ocpp": in the list of services, in `/etc` and
in the log.

`ocpp-setup` only applies the settings. An operator also stops the engine, and
reads its log, and must know which services the install has (ADR 0049).

## Decision

- The package is `evcore-ocpp`, and `ocpp-server` is `evcore-ocpp-server`.
- On the host, the names stay: the services `ocpp`, `ocpp-gateway` and
  `ocpp-queue`, the program `ocpp`, the folder `/etc/ocpp`, and the user and the
  database `ocpp`.
- `ocpp-ctl` takes the place of `ocpp-setup`. `ocpp-ctl reconfigure` applies the
  settings. `status`, `start`, `stop`, `restart` and `tail` act on the services of
  the install, for its size.
- `evcore-ocpp` replaces the package `ocpp` of v0.11.1 and earlier. It keeps the
  settings and the data.
- The README and the description of the package say that the OCA has no part in
  EVcore.

## Consequences

- The Go module, the container images, the Helm chart and the archives keep their
  names. They have the name of the owner in their path, `evcorehq`.
- The change from `ocpp` to `evcore-ocpp` is a new install for dpkg and rpm, so it
  starts an engine that somebody stopped.
- dpkg keeps the old package in its list, without files. Its purge deletes
  `/etc/ocpp`, which the new package uses.
- The repositories with our packages must ask for the new names from the next
  release on.
