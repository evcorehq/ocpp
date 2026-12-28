# mask

Package `mask` makes a payload safe for a trace: every password, token and key
shows as `***`.

It fails closed. When it cannot read something, it hides it: `JSON` gives only
the size of data that is not JSON, and `Arguments` hides every argument of a
query that names a secret.

When a new message or a new table holds a secret, add its field name here and a
case in `mask_test.go`. [ADR 0038](../../docs/adr/0038-payloads-in-traces.md)
says what may be shown.

[Back to ocpp](../../README.md)
