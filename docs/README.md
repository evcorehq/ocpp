# ocpp documentation

This folder holds the documents that do not fit in godoc.

| Path | What it holds |
| --- | --- |
| [design.md](design.md) | The design of the whole engine: pieces, programs, settings, stack |
| [install.md](install.md) | The installs (Compose, Helm, Linux packages), their parts, and how a CSMS, a test bench or an energy management system uses the engine |
| [certificates.md](certificates.md) | How to make the certificate of the gateway with a CA of your own, and move the stations to security profile 2 |
| [telemetry.md](telemetry.md) | Traces, metrics and logs for the operator: how to turn them on, what to look for |
| [testing.md](testing.md) | The testing policy: test levels, what a change owes, coverage floors, how to run each level |
| [adr/](adr/README.md) | Architecture decision records: one file per decision |

The API reference is on
[pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp), written in
the package comments and examples.
