# gen

Package `gen` is generated code: sqlc writes one method for each query of
[`queries`](../queries), with the types of the [`migrations`](../../migrations).

Do not edit these files. [`postgres`](../README.md) says how to change a query
and generate the code again. CI fails when the code and the queries differ.

Only package `postgres` uses it. It is not a stable API: use the stores of
`postgres`.

[Back to ocpp](../../README.md)
