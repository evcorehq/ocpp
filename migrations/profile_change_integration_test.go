//go:build !unit && !functional

package migrations

import (
	"testing"
)

// A change to a lower security profile from v0.4.0 or earlier would still let
// anyone connect as the station after the upgrade.
func TestUp_EndsChangesToALowerProfile(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	database := databaseBefore(t, "0012")

	execute(ctx, t, database, `
		INSERT INTO station (operator_id, identity_key, identity,
			security_profile, profile_changes)
		SELECT operator_id, key, upper(key), profile, changes::json
		FROM operator, (VALUES
			('lower', 1, '[{"messageId":"a","profile":0}]'),
			('same', 2, '[{"messageId":"a","profile":2}]'),
			('higher', 1, '[{"messageId":"a","profile":2}]'),
			('mixed', 1, '[{"messageId":"a","profile":3},
				{"messageId":"b","profile":0},
				{"messageId":"c","profile":2}]'),
			('none', 0, '[]')
		) AS station (key, profile, changes)`)

	err := Up(ctx, database)
	if err != nil {
		t.Fatalf("Up: %v", err)
	}

	for key, want := range map[string]string{
		"lower":  "",
		"same":   "",
		"higher": "a:2",
		"mixed":  "a:3 c:2",
		"none":   "",
	} {
		var got string

		err := database.QueryRowContext(ctx, `
			SELECT coalesce(string_agg((change ->> 'messageId') || ':' ||
				(change ->> 'profile'), ' ' ORDER BY place), '')
			FROM station, json_array_elements(profile_changes)
				WITH ORDINALITY AS changes (change, place)
			WHERE identity_key = $1`, key,
		).Scan(&got)
		if err != nil || got != want {
			t.Errorf("%s: open changes %q (%v), want %q", key, got, err, want)
		}
	}
}
