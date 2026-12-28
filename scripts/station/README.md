# scripts/station

Command `station` checks a running engine from the outside, with a simulated
charging station of OCPP 1.6. It creates the station `INSTALL-CHECK`, connects
it, sends a BootNotification, answers a Reset that it asks for itself, and
deletes the station.

```sh
OCPP_API_TOKEN=... go run ./scripts/station \
    -api http://localhost:8080 -stations ws://localhost:9000
```

It exits 0 and prints one line when each step works, within one minute.
Otherwise it names the step that failed.

CI runs it on the [Compose file](../../compose.yaml) and on the [Helm
chart](../../charts/ocpp), each with and without ocpp-proxy. It is no load test
and no conformance test: use [Octane](https://github.com/evcorehq/octane) for
those.

[Back to ocpp](../../README.md)
