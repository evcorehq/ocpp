# Install and connect the engine

One install of this repository is a whole OCPP engine: it takes the
connections of the stations and answers them. It needs no CSMS to start.

## What an install holds

```text
                          +--------- the engine ----------+
station --> (ocpp-proxy) --> gateway --> queue --> core --> PostgreSQL
                          +-------------------------|-----+
                                                    |
                     your software: APIs (gRPC, REST, MCP) and Decider
```

| Part | Default | To leave it out or replace it |
| --- | --- | --- |
| Core | On | Always there |
| [Gateway](https://github.com/evcorehq/ocppgateway) | On | Run it elsewhere, on the same queue |
| Queue, Valkey | On | Give the URL of your Redis or Valkey, or `memory://` for a [small install](#small-and-large) |
| PostgreSQL | On | Give the URL of your database, PostgreSQL 16 or later |
| [ocpp-proxy](https://github.com/evcorehq/ocpp-proxy) | Off | Turn it on to share the stations with other systems |
| CSMS | None | Connect yours to the APIs and the Decider |
| Telemetry | Off | Give the URL of an OTLP collector |

The Linux package is a small install, and uses the PostgreSQL of the
distribution. The other two installs are large, and bring their own PostgreSQL
and Valkey:

| Install | For | Start |
| --- | --- | --- |
| [Docker Compose](#docker-compose) | A laptop, a test bench, a small site | `docker compose up` |
| [Helm chart](#helm-chart) | Kubernetes | `helm install` |
| [Linux packages](../README.md#linux-packages) | A host with systemd | `apt install` or `dnf install`. ocpp-proxy is not in them |

## Small and large

The queue URL, `OCPP_QUEUE_URL`, sets the size of an install
([ADR 0049](adr/0049-small-install-in-one-program.md)):

| | Small | Large |
| --- | --- | --- |
| `OCPP_QUEUE_URL` | `memory://` | The address of a Redis or Valkey server |
| Programs | `ocpp` only. It is the gateway too | `ocpp` and `ocpp-gateway`, one or more of each |
| Needs | PostgreSQL | PostgreSQL, and Redis or Valkey |
| A restart of `ocpp` | Makes every station connect again | Disconnects no station |

Run exactly one `ocpp` with `memory://`: a second one does not see the stations of
the first. To grow, change the queue URL and start the gateways. The database
stays as it is. With the Linux package, `sudo ocpp-ctl reconfigure` does that.

## Docker Compose

```sh
export OCPP_API_TOKEN="$(openssl rand -hex 32)"
docker compose up --build --detach --wait
```

| To | Do |
| --- | --- |
| Use your own database or queue | Set `OCPP_DATABASE_URL` or `OCPP_QUEUE_URL` |
| Add ocpp-proxy | Add `-f compose.yaml -f compose.proxy.yaml` |
| Run without the gateway | Add `--scale gateway=0` to `up` |
| Connect your CSMS | Set `OCPP_DECIDER_ADDRESS` |

## Helm chart

Each release puts the chart on ghcr.io, with the version of the release:

```sh
helm install ocpp oci://ghcr.io/evcorehq/charts/ocpp \
    --set stations.service.type=LoadBalancer
```

From a clone of this repository, use `charts/ocpp` in place of the address. The
notes after the install say how to read the API token and where the stations
connect.

[`values.yaml`](../charts/ocpp/values.yaml) describes every value. The common
ones:

| To | Set |
| --- | --- |
| Use your own database | `database.enabled=false`, `database.url` |
| Use your own queue | `queue.enabled=false`, `queue.url` |
| Give the secrets yourself | `existingSecret` |
| Turn on `wss` | `gateway.tlsSecret`, or `proxy.tlsSecret` with ocpp-proxy |
| Add ocpp-proxy | `proxy.enabled=true`, `proxy.systems` |
| Run without the gateway | `gateway.enabled=false` |
| Connect your CSMS | `core.deciderAddress` |
| Run more instances | `core.replicas`, `gateway.replicas` |
| Turn off the network policies | `networkPolicy=false` |

The certificate in `gateway.tlsSecret` needs the FQDN of the gateway as its
commonName and an organizationName (A00.FR.509 and A00.FR.510). A
domain-validated certificate, for example from Let's Encrypt, has no
organizationName, and the gateway does not start with it.
[certificates.md](certificates.md) shows how to make one with a CA of your own.

The PostgreSQL and the Valkey of the chart have one instance each and no backup.
For production, use servers that you already operate. Each core opens at most 40
connections to the database. The PostgreSQL of the chart allows enough of them
for `core.replicas` and for the extra cores during an update. On your own server,
set `max_connections` for that.

Only the core and the gateway reach the Valkey of the chart, with a password.
Only the core and ocpp-proxy reach its PostgreSQL, and no pod reaches the admin
port of the proxy. With ocpp-proxy, only the proxy reaches the gateway, so no
station goes around it. This needs a cluster network that supports
NetworkPolicy. A gateway that you run elsewhere, on the queue of the chart,
needs a NetworkPolicy of your own.

From v0.10.0 to a later version, stop every core and wait for its end before the
update. The update changes how the database stores the messages that the CSMS
asked a pending station for. A core of v0.10.0 cannot read the new form, so it
could not serve such a station.

```sh
kubectl scale deployment <release>-core --replicas 0
kubectl wait pod --for delete --timeout 2m \
  --selector app.kubernetes.io/instance=<release>,app.kubernetes.io/component=core
```

Then upgrade as usual. Helm 4 can report a conflict about `replicas`, because
`kubectl` changed it: add `--force-conflicts` to this one upgrade.

With a Linux package, run `sudo systemctl stop ocpp` on every host that runs a
core with this database, before you update any of them. After the update, run
`sudo systemctl start ocpp` there: the package does not start a service that you
stopped.

`helm uninstall` keeps the Secret `<release>-engine` and the volumes of the
database and the queue, so a new install with the same name has the same API
token and data. To delete them too:

```sh
kubectl delete secret <release>-engine
kubectl delete pvc data-<release>-database-0 data-<release>-queue-0
```

## Three ways to use the engine

### Build a CSMS

The engine speaks OCPP, and your software takes the business decisions. You
write no OCPP:

1. Serve the Decider of [ocppapi](https://github.com/evcorehq/ocppapi), and
   set its address. The core asks it, for example, whether an idTag may charge.
2. Create the stations with the Administration API.
3. Send commands, such as RequestStartTransaction, with the Command API.
4. Follow what happens with the Events API, and read the last known state with
   the Data API.

[tcsms](https://github.com/evcorehq/tcsms) is a small
example. `docker compose -f compose.yaml -f compose.demo.yaml up --build` runs
it.

### Run a test bench

Use the default install. It has no CSMS, so the core gives the fallback answers
of the spec: a BootNotification gets `Pending`, and each request that needs a
business answer gets the CALLERROR `InternalError`
([ADR 0017](adr/0017-decider-fallback-per-message.md)).

1. Create the station, then point it at `ws://<host>:9000/<station id>`.
2. Send it commands with REST, for example `Reset`.
3. Read what it sent with the Data and Events APIs.

To test a whole charge, add a CSMS that accepts the station: tcsms
of `compose.demo.yaml`, or a Decider of your own.

### Connect an energy management system

There are two ways, and the first is the simplest:

- **Through the APIs of the engine.** The energy management system reads the
  meter values from the Events or Data API, and limits the power with the
  Command API, for example with SetChargingProfile. It speaks no OCPP. Use this
  way when the engine is the one CSMS side of the stations.
- **Through ocpp-proxy.** The stations connect to the proxy, which passes them
  on to the main CSMS and to the other systems. Each system speaks OCPP, and
  sends only the commands that you allow. Use this way when the energy
  management system already speaks OCPP, or when the stations belong to a CSMS
  that is not this engine.

With the proxy, name the energy management system in a file `values.yaml` for
Helm:

```yaml
proxy:
  enabled: true
  systems:
    - name: energy
      url: wss://energy.example.com/ocpp
      commands: [SetChargingProfile, ClearChargingProfile]
```

or in a variable for Compose:

```sh
export OCPP_PROXY_SYSTEMS='{"systems":[{"name":"energy",
  "url":"wss://energy.example.com/ocpp","commands":["SetChargingProfile"]}]}'
docker compose -f compose.yaml -f compose.proxy.yaml up --build
```

This engine is then the main CSMS. For another main CSMS, set `proxy.mainUrl` to
its address.

## Check an install

This command connects a simulated station. It creates the station, sends a
BootNotification, answers a Reset and deletes the station again:

```sh
OCPP_API_TOKEN=... go run ./scripts/station \
    -api http://localhost:8080 -stations ws://localhost:9000
```

CI runs it on the Compose file and on the Helm chart, each with and without
ocpp-proxy.
