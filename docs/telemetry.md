# Traces, metrics and logs

The core and the gateway record what they do with
[OpenTelemetry](https://opentelemetry.io/). This page is for the operator: how
to turn it on, and what to look for. The reasons are in
[ADR 0037](adr/0037-opentelemetry.md) and
[ADR 0038](adr/0038-payloads-in-traces.md).

## Try it

`compose.telemetry.yaml` starts the engine with a collector and
[Grafana](https://github.com/grafana/docker-otel-lgtm), for development and
demos:

```sh
export OCPP_API_TOKEN="$(openssl rand -hex 32)"
docker compose -f compose.yaml -f compose.telemetry.yaml up --build
```

Open <http://localhost:3000>, then **Explore**. Choose Tempo for the traces,
Prometheus for the metrics and Loki for the logs.

## Send it to a collector of your own

Give both programs the base URL of an OTLP/HTTP collector:

```sh
OCPP_TELEMETRY_ENDPOINT=http://collector.example:4318
```

- Without it, the programs send nothing. They still write their log, as JSON on
  standard error.
- The programs send every trace, and no credentials. Do the sampling and the
  login to a commercial backend in the collector.
- A collector that is away does not slow a station. The programs drop what does
  not fit in their buffer.

## Find a problem

| Question | Where to look |
| --- | --- |
| What happened to one message? | Search the logs for its `message_id`, then open the trace of its `trace_id` |
| What did one station do? | Traces with `{span.ocpp.station_id="CP001"}`, logs with `station_id` |
| What did the stations of one operator do? | Traces with `{span.ocpp.operator="energia-sur"}`, logs with `operator` |
| Why did a station not connect? | The log line "station refused" of the gateway, with `http_status` |
| Why did a station get `Pending` or a fallback? | The log line "decider gave no answer" of the core |
| Why was a CALL refused? | The log line "call refused", with the field and the rule |
| Why did a command fail? | The log line "command not answered" |
| Is the core too slow? | `ocpp.core.queue.wait`: the time a frame waits before the core takes it |

The log level comes from `OCPP_LOG_LEVEL`. With `debug`, the core writes one
line "message handled" for each CALL, with its `duration_ms`.

## Traces

A message is one trace, from the socket in the gateway, through the queue and
the core, to the queries and the Decider of the CSMS:

```text
frame from station                      ocpp-gateway
└─ handle frame                         ocpp
   ├─ answer BootNotification
   │  ├─ …DeciderService/BootNotification
   │  └─ SQL …
   └─ frame to station                  ocpp-gateway
```

- A connection is not a trace, because it can stay open for weeks. Its messages
  share `ocpp.connection_id`.
- A command goes on with the trace of the CSMS, when the CSMS sends a
  `traceparent` with its request.
- OCPP cannot carry a trace. So the answer of the station to a command is a
  trace of its own, with a link to the command.
- "node heartbeat" and "check gateway nodes" run all the time. Filter them out
  in the collector when they cost too much.

## Metrics

| Metric | What it measures |
| --- | --- |
| `ocpp.gateway.connections` | Open connections, by version |
| `ocpp.gateway.connection.requests` | Connection requests, by HTTP status |
| `ocpp.gateway.frame.size` | Size and number of the frames, by direction |
| `ocpp.core.queue.wait` | Time from the gateway to the core |
| `ocpp.core.message.duration` | Time and number of the CALLs and SENDs, by version, action, direction and outcome |
| `http.server.request.duration` | REST and MCP requests |
| `rpc.server.call.duration` | gRPC requests |
| `rpc.client.call.duration` | Calls to the Decider |
| `db.client.operation.duration` | Queries, by name |
| `db.client.connection.count` | Database connections, in use and idle |
| `go.*` | Memory and goroutines of the program |

`ocpp.core.message.duration` has the direction `received` for a CALL or a SEND
of a station, and `sent` for a command. Its outcomes are:

| Outcome | Meaning |
| --- | --- |
| `answered` | The CALL got a CALLRESULT |
| `refused` | The CALL got a CALLERROR |
| `taken` | The core took a SEND message, which gets no answer |
| `dropped` | A SEND message broke the spec. The log has the rule |
| `offline` | The station closed its connection before the core could send the command. The core does not count a command to a station without a connection: the API answers it with `UNAVAILABLE` |
| `no_answer` | The station did not answer in time, or closed its connection after the core sent the command |
| `not_sent` | The time ran out while an earlier command waited for its answer |
| `not_allowed` | OCPP does not let the core send this command |
| `canceled` | The CSMS stopped waiting |
| `failed` | A fault of the core. The log has the error |

Prometheus writes the names with `_` and adds the unit, for example
`ocpp_core_message_duration_seconds_count`. No metric has a station id: search
the traces or the logs for one station.

## Payloads

By default the traces hold no payload. To see them, give the core:

```sh
OCPP_TELEMETRY_PAYLOADS=true
```

| Attribute | What it holds |
| --- | --- |
| `ocpp.request`, `ocpp.response` | The payload of a CALL and of its answer |
| `ocpp.rpc.request`, `ocpp.rpc.response` | A request of the CSMS or to its Decider, and the answer |
| `db.query.parameter.0`, `.1`, … | The arguments of a query |

- Passwords, tokens and keys show as `***`. The core knows them by the name of
  their field, key or variable, so a secret in free text, such as the data of a
  DataTransfer, can show.
- Data that is not JSON shows its size only. A payload is cut at 16 KiB.
- Metrics and logs never hold a payload.

## Personal data

The telemetry always holds station ids and the slugs of the operators. With
`OCPP_TELEMETRY_PAYLOADS=true`, the traces also hold idTags, which name drivers.
Limit who can read them.

When the CSMS deletes a station, the engine makes its own history anonymous
([ADR 0033](adr/0033-soft-delete-of-stations.md)), but it cannot reach what the
collector already has. Set the retention there.
