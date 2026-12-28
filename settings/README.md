# settings

[![Go Reference](https://pkg.go.dev/badge/github.com/evcorehq/ocpp/settings.svg)](https://pkg.go.dev/github.com/evcorehq/ocpp/settings)

Package `settings` reads and checks the settings of the core. All of them are
environment variables, and the list is closed: a setting changes where the core
connects, never how it speaks OCPP ([ADR
0022](../docs/adr/0022-closed-settings-list.md)).

```go
core, err := settings.Load(os.LookupEnv)
if err != nil {
    // The text names the variable. It never shows a value that can be secret.
}
```

`Load` takes a function, so a test gives it a map and changes no environment.

The table of all settings, with those of the gateway, is in
[docs/design.md](../docs/design.md#settings).

## Add a setting

A new setting needs a decision record. Then change these places together: `Core`
and `Load`, the package comment, the table in `docs/design.md`,
[`packaging/ocpp.env`](../packaging/ocpp.env), [`compose.yaml`](../compose.yaml)
and the [Helm chart](../charts/ocpp/values.yaml).

[Back to ocpp](../README.md)
