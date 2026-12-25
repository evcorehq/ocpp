# 0033. Deleting a station keeps an anonymous history

- Status: Accepted
- Date: 2026-12-25

## Context

DeleteStation of the Administration API deleted every row of the station. The
energy and the transactions of the past went with it, so the totals of an
operator changed. Keeping the rows as they are would keep personal data that
nobody needs any more: an idTag names a driver.

## Decision

DeleteStation is a soft delete, and it anonymizes.

- The row of the station stays in `station`, with the time in `deleted_at`. No
  API returns it, and the station can no longer connect.
- The station gets a random pseudonym, `deleted-` and 26 characters, in every
  table and in every event. The identity is free again: a new station with the
  same identity starts without a history.
- Each idTag and parentIdTag gets a random pseudonym. It is the same in all the
  rows of that station, so the transactions of one driver still belong
  together. Another deleted station gives the same idTag another pseudonym.
- These go: the password hash, the open changes of password and profile, the
  connection and the session, the serial numbers of the Charge Point, the
  Charge Box and the meter, the ICCID, the IMSI, the data of DataTransfer, the
  free texts (`info`, `vendorErrorCode`, `techInfo`, the close reason), and the
  readings in SignedData format, which can hold the identity of the driver.
- These stay: the times, the connectors, the meter readings, the status codes,
  the vendor, the model and the firmware version.
- Nothing stores the link between a pseudonym and what it replaces.

It all happens in one database transaction.

## Consequences

- It cannot be undone.
- The event ids do not change, so a CSMS goes on with its stream. An event that
  it has not read yet arrives anonymous.
- The engine cannot change what a CSMS has already stored, nor a backup of the
  database.
- A text of an event stays only when the code names its field, so a new field
  is anonymous by default. A new OCPP version needs its own part in
  `postgres/anonymize.go` when it stores a history.
