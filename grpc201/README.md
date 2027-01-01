# grpc201

The gRPC side of OCPP 2.0.1: the packages that join the
[ocpp201](https://github.com/evcorehq/ocpp201) engine to the software of the
CSMS.

| Package | Who calls whom | What it carries |
| --- | --- | --- |
| [`data`](data) | Your software calls the engine | The last known state of a Charging Station |
| [`events`](events) | Your software subscribes to the engine | What the Charging Stations report, in order |
| [`decider`](decider) | The engine calls your software | A question that only the business can answer |

```text
             +------- data, events ------> engine --> Charging Station
your software
             <-------- decider ----------- engine
```

The messages are in
[ocppapi](https://github.com/evcorehq/ocppapi/tree/main/ocpp201). None of these
packages opens a database: each one has a small port, which the core connects to
its stores and sessions. So a program with its own engine can use one package
alone.

[`grpc16`](../grpc16) and [`grpc21`](../grpc21) hold the same three packages for
the other versions, because their messages differ. One API for every version
sends the commands: [`grpcapi`](../grpcapi) ([ADR 0044](../docs/adr/0044-one-api-for-every-version.md)).

[Back to ocpp](../README.md)
