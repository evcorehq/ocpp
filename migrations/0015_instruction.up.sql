-- triggered held the Actions that a pending station could send. It now holds
-- what the CSMS asked for:
--   [{"messageId": "...", "action": "...", "requestId": 1, "evseId": 1,
--     "connectorId": 1, "once": true, "accepted": true}].
-- Without a requestId, an evseId or a connectorId, it stands for every one.
--
-- An old row does not say which CALL asked for an Action, or whether the
-- station accepted it. So the station can send it until the CSMS answers a
-- BootNotification with another status.
UPDATE station_state SET triggered = (
    SELECT json_agg(json_build_object(
        'messageId', '', 'action', action, 'once', false, 'accepted', true
    ) ORDER BY place)
    FROM json_array_elements_text(triggered)
        WITH ORDINALITY AS actions (action, place)
)
WHERE json_array_length(triggered) > 0;
