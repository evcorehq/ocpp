# ADR 0023: Test first, toward certification

- **Status:** Accepted
- **Date:** 2026-12-20

## Context

The engine aims at OCA certification. The certification test cases group the
work differently from the feature profiles. Octane, the test tool, has its own
rules: stories derive from the spec and carry no test case ids (Octane ADR
0014), and it works on the wire only (Octane principle XI).

## Decision

- Way of working: test first, aiming at certification. The certification test
  cases set the order of the work. The spec sets the content of every test.
- Testing: Octane is the test tool, improved as needed. CitrineOS v2.1.0 is the
  behaviour baseline.
- The certification map (test case ids only, no titles or text) and the
  discrepancy log live in evcorehq/ocpp-conformance.
- Test control: Octane gets a control contract for operator steps (register a
  station, provision a token, ask the CSMS to send a command, set the
  BootNotification answer). The verdict still comes from the wire only. This
  amends Octane principle XI through an Octane ADR.
- The control adapters live outside every CSMS under test, in
  evcorehq/ocpp-conformance. The engine and the reference CSMS carry no
  test-only code.

## Consequences

- The engine is equivalent to CitrineOS on a story when the story passes on
  both, both exchange the same sequence of messages, and each payload is equal
  once free values are removed (message ids, timestamps, transaction ids,
  intervals).
- CitrineOS results are recorded once per CitrineOS version, so pull request CI
  does not start CitrineOS. A weekly job runs them live.
- Every engine Go test names the spec section it checks. A spec rule that
  CitrineOS breaks is covered by a Go test and logged as a discrepancy.
