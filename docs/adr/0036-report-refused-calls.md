# 0036. The core reports each CALL that it refuses

- Status: Accepted
- Date: 2026-12-25

## Context

The spec forbids a field that a message does not define: "It is not allowed to
add extra fields/values to OCPP messages" (OCPP-J 1.6 errata v1.0, item 3.1),
and OCPP 2.0.1 Part 4 section 9 leaves only `customData` for that. So the core
answers such a CALL with a CALLERROR. Real stations can break this rule, and
others.

A station sends a refused transaction message again, and discards it after its
last attempt (OCPP 1.6 section 3.7.1, OCPP 2.0.1 E13.FR.04). The CSMS then never
learns the end of that transaction. Until now the core said nothing about a
refusal: no log line and no event.

## Decision

The core stays strict, without a setting to change that
([ADR 0022](0022-closed-settings-list.md)). It reports each refusal in two
places:

- **An event.** The Events API sends `CallRefused` with the Action, the message
  ID, the errorCode, the errorDescription and the payload as the station sent
  it. The version engine saves it before it answers. The CSMS decides what to
  do with the payload.
- **A log line.** "call refused", at level WARN, with `station_id`, `action`,
  `message_id`, `error_code` and `error_description`. The description names the
  field and the rule. The line has no payload and no value of a field, because
  they can hold personal data.

An event is for a CALL whose payload breaks a rule, or whose Action has no
handler. Two other refusals give no event:

- A station of OCPP 2.0.1 or 2.1 that the CSMS has not accepted yet gets
  SecurityError. That is how the spec wants it (B02.FR.09, B03.FR.07), so the
  core only logs it.
- InternalError is a fault of the core, which it returns as an error.

This holds for OCPP 1.6, 2.0.1 and 2.1. A SEND message of OCPP 2.1 gets no
answer (Part 4, section 4.2.4), so it gives no event when the core cannot use
it: the core only logs it.

## Alternatives

- A setting that accepts undefined fields. It changes protocol behaviour, and a
  station that needs it fails with every other strict CSMS too.
- Accept the message and drop the unknown field. The CSMS and the station would
  then believe different things, and nobody would see it.

## Consequences

- The CSMS can bill a transaction whose last message was refused.
- The operator can count how often each station model breaks the spec.
- A station that sends the same wrong message again and again adds an event each
  time, as a valid message does.
- The deletion of a station removes the payload and the description from its
  events ([ADR 0033](0033-soft-delete-of-stations.md)).
