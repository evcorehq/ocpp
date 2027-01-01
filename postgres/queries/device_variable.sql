-- PutVariables takes a JSON list of keys, each one once, and a JSON list with
-- their reports, because one report of a station can hold hundreds of variables.
-- The lists are apart because the text of a key would decode a report beside it,
-- and PostgreSQL has no text with U+0000, which a value can hold.
-- name: PutVariables :exec
INSERT INTO device_variable AS kept (
    operator_id, identity_key, subprotocol, variable_key, report
)
SELECT
    sqlc.arg(operator_id),
    lower(sqlc.arg(identity)::text),
    sqlc.arg(subprotocol),
    variable.key,
    variable.report
FROM ROWS FROM (
    json_array_elements_text(sqlc.arg(keys)::json),
    json_array_elements(sqlc.arg(reports)::json)
) AS variable (key, report)
ON CONFLICT (operator_id, identity_key, subprotocol, variable_key) DO UPDATE
SET report = excluded.report
WHERE kept.report::text IS DISTINCT FROM excluded.report::text;

-- FindVariables takes a JSON list of keys, like PutVariables.
-- name: FindVariables :many
SELECT report
FROM device_variable
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = lower(sqlc.arg(identity)::text)
    AND subprotocol = sqlc.arg(subprotocol)
    AND variable_key IN (
        SELECT json_array_elements_text(sqlc.arg(keys)::json)
    );

-- name: ListVariables :many
SELECT report
FROM device_variable
WHERE operator_id = sqlc.arg(operator_id)
    AND identity_key = lower(sqlc.arg(identity)::text)
    AND subprotocol = sqlc.arg(subprotocol)
    AND variable_key > sqlc.arg(after_key)
ORDER BY variable_key
LIMIT sqlc.arg(max_count);
