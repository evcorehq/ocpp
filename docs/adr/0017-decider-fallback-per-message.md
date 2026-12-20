# ADR 0017: Decider fallback per message

- **Status:** Accepted
- **Date:** 2026-12-20

## Context

The 2026-12-01 design answered a slow Decider with CALLERROR InternalError for
every message. Some messages have a fallback that the spec defines instead, and
a CALLERROR there is wrong.

## Decision

When the Decider does not answer in time, or no Decider is set, the engine sends
the answer the spec defines for that message. Where the spec defines none, it
sends CALLERROR InternalError. It never invents a business answer.

| Message                                                         | What the engine sends                        | Source                                                                            |
| --------------------------------------------------------------- | -------------------------------------------- | --------------------------------------------------------------------------------- |
| BootNotification                                                | status Pending, with a retry interval        | RegistrationStatus: Pending means the CSMS is not yet ready to accept the station |
| SignCertificate                                                 | status Rejected                              | A02.FR.12, A03.FR.12                                                              |
| GetCertificateStatus                                            | status Failed                                | M06.FR.04                                                                         |
| Get15118EVCertificate, and the 1.6 Plug and Charge DataTransfer | status Failed                                | Iso15118EVCertificateStatusEnumType; ISO 15118 PnC with OCPP 1.6, section 3.2     |
| Transaction messages                                            | CALLERROR InternalError; the station retries | OCPP 1.6 section 3.7.1; 2.0.1 E13.FR.01 to 04                                     |
| Authorize, DataTransfer and every other message                 | CALLERROR InternalError                      | OCPP-J 1.6 Table 7; 2.0.1 and 2.1 Part 4                                          |

## Consequences

- Each row has an Octane story or a Go test. M1 checks the BootNotification row
  against CitrineOS.
- The Decider deadline stays below the station's message timeout. In 2.x the
  station's MessageTimeout gives that limit; the spec's guideline is 30 s.
- A POS approval behind Authorize can take 30 to 60 s (Filling stations white
  paper). A reply after the station's timeout is lost, so the CSMS must answer
  within the deadline.
