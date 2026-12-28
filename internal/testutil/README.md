# testutil

Package `testutil` holds the tests that every `operator.Store` must pass. The
stores in [`operator`](../../operator) and [`postgres`](../../postgres) run
them, so both behave the same.

`OperatorStore` checks the rules. `OperatorStoreFault` checks that a store
reports a failure of its server.

[Back to ocpp](../../README.md)
