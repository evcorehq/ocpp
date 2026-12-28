-- v0.4.0 and earlier stored a change of a station to a lower security profile
-- too (station.profile_changes, 0005). The core admits a station with the
-- profile of an open change. With profile 0, that is anyone without a password.
-- So only the changes to a higher profile stay, in their order.
UPDATE station
SET profile_changes = (
    SELECT coalesce(json_agg(change ORDER BY place), '[]')
    FROM json_array_elements(station.profile_changes)
        WITH ORDINALITY AS changes (change, place)
    WHERE (change ->> 'profile')::integer > station.security_profile
)
WHERE EXISTS (
    SELECT FROM json_array_elements(station.profile_changes) AS change
    WHERE (change ->> 'profile')::integer <= station.security_profile
);
