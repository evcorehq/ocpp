# 0048. A slow Decider loses calls

- Status: Accepted
- Date: 2027-01-01

This replaces a part of [ADR 0017](0017-decider-fallback-per-message.md): the
promise that a slow Decider gets every call.

## Context

The core works on 64 messages at once. A message that needs an answer of the
Decider holds one of these places until the answer comes, and also while it waits
for its turn. ADR 0017 made two promises:

1. A slow Decider gets every call, one after the other.
2. 16 places stay free for the messages that ask no Decider.

Both cannot hold. The Decider of one operator needed 4 seconds for each answer,
and 192 of its stations booted at once. 32 calls ran, and 32 waited. A station of
another operator then waited 20 seconds for its connection, and the gateway gives
up after 10.

More places only move the limit. A shorter deadline for the Decider would cut a
CSMS that works today.

## Decision

The second promise wins.

| A call to the Decider finds                               | What happens                                                                 |
| --------------------------------------------------------- | ---------------------------------------------------------------------------- |
| A free place                                              | It runs, until its own deadline                                              |
| No free place                                             | It waits 1 second at most, then it gets the fallback of ADR 0017             |
| No free place, after such a wait                          | It gets the fallback at once. That ends when a later call finds a free place |
| No free place, and no answer of the Decider for 5 seconds | The Decider hangs. Until it answers again, it gets one call at a time        |

The places are 32 for the Decider of one operator, and 48 for all of them
together. A call needs a place of both, and can wait 1 second for each. Only a
call that the Decider got says something about it: when other Deciders hold
every place, a Decider that works does not count as one that hangs.

A call that waits holds a receiver too. So the 16 receivers that stay free can be
taken for about 1 second, when many calls wait at the same time.

## Consequences

- One Decider, slow or not, delays the stations of the other operators by about 1
  second at a time.
- A burst costs nothing when the Decider answers within 1 second. 64 messages come
  at once, 32 run, and each answer makes room for one that waits.
- A Decider that needs longer loses calls in a burst of more than 32. A station
  that boots gets Pending and tries again after the interval. An Authorize gets a
  CALLERROR InternalError.
- While Deciders that hang hold all 48 places, the calls to a Decider that works
  count as no answer too. That lasts until the deadline of the calls that hang.

| Decider                  | What must stay true                         | Test                                     |
| ------------------------ | ------------------------------------------- | ---------------------------------------- |
| One hangs                | It gets one call at a time                  | `TestDeciderGate_hangs`                  |
| Several hang             | Another operator waits 1 second             | `TestCore_hungDeciders`                  |
| Works, while others hang | It gets all its calls afterwards            | `TestDeciderGate_healthyAfterOthersHung` |
| Answers after a hang     | It gets all its calls with its first answer | `TestDeciderGate_hangs`                  |
| Slow                     | Another operator connects in time           | `TestCore_slowDecider`                   |
| Works, in a burst        | It loses no call                            | `TestDeciderGate_burst`                  |
