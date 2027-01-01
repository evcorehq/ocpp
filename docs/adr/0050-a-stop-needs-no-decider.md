# 0050. A stop of OCPP 1.6 needs no Decider

- Status: Accepted
- Date: 2027-01-01

This replaces a part of [ADR 0017](0017-decider-fallback-per-message.md): the
answer to a StopTransaction of OCPP 1.6 when the Decider gives none.

## Context

ADR 0017 treats the transaction messages of every version alike. Without an
answer of the Decider, the station gets CALLERROR InternalError and sends the
message again.

In OCPP 1.6, the station may give up. It tries as often as its
`TransactionMessageAttempts` says (section 3.7.1), and then drops the message.
The core had stored nothing, so the stop and the last meter value were lost. The
transaction stayed open for ever. An install without a Decider lost every stop
that had an idTag.

The spec needs no decision here:

- "The Central System cannot prevent a transaction from stopping. It MAY only
  inform the Charge Point it has received the StopTransaction.req and MAY send
  information about the idTag" (section 4.10).
- `idTagInfo` is optional in StopTransaction.conf (section 6.50).

## Decision

The core stores the stop in every case. When the Decider gives no answer, the
StopTransaction.conf has no `idTagInfo`. The log still has the fault of the
Decider.

The other transaction messages do not change, because their answer needs the
Decider. One exception is in ADR 0017: in OCPP 2.x, a token of the type
NoAuthorization gets Accepted.

| Message                                    | Without an answer of the Decider | Why                                       |
| ------------------------------------------ | -------------------------------- | ----------------------------------------- |
| StopTransaction, OCPP 1.6                  | The stop is stored               | `idTagInfo` is optional                   |
| StartTransaction, OCPP 1.6                 | CALLERROR InternalError          | `idTagInfo` is required (section 6.46)    |
| TransactionEvent with an idToken, OCPP 2.x | CALLERROR InternalError          | The answer must have a status (E01.FR.12) |

## Consequences

- No stop of OCPP 1.6 is lost because of the Decider.
- The station learns nothing about the idTag from such an answer, and its
  authorization cache stays as it is.
- The Decider gets no second chance: the station does not send the stop again. The
  CSMS still learns about the stop from its event.
- The tests are `TestHandleCall_StopTransactionNoAnswer` and
  `TestHandleCall_StopTransactionNoDecider` in evcorehq/ocpp16. A conformance
  test cannot cover it, because a station cannot make the Decider fail.
