-- PutVariables takes a JSON list of {"key": "...", "report": {...}} with each
-- key once, because one report of a station can hold hundreds of variables.
-- name: PutVariables :exec
INSERT INTO device_variable AS kept (
    identity_key, subprotocol, variable_key, report
)
SELECT
    lower(sqlc.arg(identity)::text),
    sqlc.arg(subprotocol),
    item ->> 'key',
    item -> 'report'
FROM json_array_elements(sqlc.arg(variables)::json) AS item
ON CONFLICT (identity_key, subprotocol, variable_key) DO UPDATE
SET report = excluded.report
WHERE kept.report::text IS DISTINCT FROM excluded.report::text;

-- name: ListVariables :many
SELECT report
FROM device_variable
WHERE identity_key = lower(sqlc.arg(identity)::text)
    AND subprotocol = sqlc.arg(subprotocol)
    AND variable_key > sqlc.arg(after_key)
ORDER BY variable_key
LIMIT sqlc.arg(max_count);
