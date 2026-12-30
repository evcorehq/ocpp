# 0028. The gateway node id setting

- Status: Accepted
- Date: 2026-12-20

## Context

The gateway contract travels over a queue keyed by station id
([ADR 0011](0011-gateway-contract-over-queue.md)). A station's socket lives on
one gateway node, and sockets cannot move. The core must send a station's
answers to the node that holds its socket, so each node needs a name on the
queue. The Connect message of the gateway contract carries it as `gateway_id`.
[ADR 0022](0022-closed-settings-list.md) closes the list of settings, and a new
setting needs a new ADR.

## Decision

The gateway program reads its node name from `OCPP_GATEWAY_ID`.

| Setting         | Program | Required |
| --------------- | ------- | -------- |
| Gateway node id | Gateway | No       |

When it is empty, the node name is the host name with the listen address, so two
gateways on one host have different names.

## Consequences

- The closed list of ADR 0022 gains one row. [docs/design.md](../design.md)
  holds the environment variable.
- Install keeps one required setting, the database URL.
- A node that restarts with the same host name and listen address keeps its
  name, for example in Docker Compose or a Kubernetes StatefulSet. Where the
  host name changes on each restart, the operator sets `OCPP_GATEWAY_ID`.
- It changes infrastructure only, never protocol behaviour.
