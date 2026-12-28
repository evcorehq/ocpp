# migrate

Package `migrate` runs SQL migrations that are embedded in the program, with
[golang-migrate](https://github.com/golang-migrate/migrate). It is the only
package that imports it. Package [`migrations`](../../migrations) holds the
files.

- One core migrates at a time: the others wait for a PostgreSQL advisory lock.
- When the context ends, it finishes the migration in progress and then stops.
- A failed migration leaves the version `dirty`, and the core refuses to start.
  The main README says how to [repair it](../../README.md#migrations).

[ADR 0031](../../docs/adr/0031-golang-migrate.md) explains the choice.

[Back to ocpp](../../README.md)
