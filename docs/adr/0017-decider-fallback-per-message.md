# 0017. Decider fallback per message

- Status: Accepted
- Date: 2026-12-20

[ADR 0050](0050-a-stop-needs-no-decider.md) replaces the answer to a
StopTransaction of OCPP 1.6.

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
| GetCertificateChainStatus                                       | status Failed for each certificate           | M07.FR.02, M07.FR.05                                                              |
| GetCertificateStatus                                            | status Failed                                | M06.FR.04                                                                         |
| Get15118EVCertificate, and the 1.6 Plug and Charge DataTransfer | status Failed                                | Iso15118EVCertificateStatusEnumType; ISO 15118 PnC with OCPP 1.6, section 3.2     |
| TransactionEvent with idToken type NoAuthorization              | status Accepted                              | C02.FR.02                                                                         |
| Any other transaction message                                   | CALLERROR InternalError; the station retries | OCPP 1.6 section 3.7.1; 2.0.1 E13.FR.01 to 04                                     |
| DataTransfer, when no Decider is set                            | status UnknownVendorId                       | OCPP 1.6 section 4.3; P02.FR.06                                                   |
| Authorize, DataTransfer and every other message                 | CALLERROR InternalError                      | OCPP-J 1.6 Table 7; 2.0.1 and 2.1 Part 4                                          |

With no Decider set, the CSMS implements no vendorId, so the answer to a
DataTransfer is not a fault. The comment of each `DeciderService` in
evcorehq/ocppapi lists the answer for every message of its OCPP version.

At most 32 calls to the Decider of one operator run at once. The others wait for
their turn, until their deadline, so a slow Decider gets every call. When all 32
places are taken and the Decider gives no answer for 5 seconds, it hangs: until
it answers again, it gets one call at a time, and the other calls do not wait. A
call without a turn counts as no answer.

At most 48 calls to the Deciders of all operators together run at once, with the
same rule of 5 seconds. The core works on 64 messages at once, so 16 places stay
free for the messages that ask no Decider. So Deciders that hang stop the
stations of the other operators for 5 seconds at most, also when several hang
together. While they hold all 48 places, the calls to a Decider that works count
as no answer too. That lasts until the deadline of the calls that hang.

The core tries again and again to reach a Decider that is away. The pause between
two attempts grows to about 2 seconds, and one attempt can take 5 seconds.
When 3 calls in a row reach their deadline without an answer, the core opens a
new connection: the old one can be dead without a sign.

## Consequences

- Each row has an Octane story or a Go test. M1 checks the BootNotification row
  against CitrineOS.
- The Decider deadline stays below the station's message timeout. In 2.x the
  station's MessageTimeout gives that limit; the spec's guideline is 30 s.
- A POS approval behind Authorize can take 30 to 60 s (Filling stations white
  paper). A reply after the station's timeout is lost, so the CSMS must answer
  within the deadline.
