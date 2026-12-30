//go:build !unit && !functional

package migrations

import (
	"testing"

	"github.com/evcorehq/ocpp/internal/migrate"
	"github.com/evcorehq/testkit/testdb"
)

// A pending station can still send the messages that the CSMS asked for before
// the upgrade.
func TestUp_KeepsTriggeredMessages(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	database := testdb.Pool(t)

	execute(ctx, t, database, "DROP SCHEMA public CASCADE")
	execute(ctx, t, database, "CREATE SCHEMA public")

	err := migrate.Up(ctx, database, Name, filesBefore(t, "0015"))
	if err != nil {
		t.Fatalf("the migrations before 0015: %v", err)
	}

	execute(ctx, t, database, `
		INSERT INTO station_state (operator_id, identity_key, identity,
			subprotocol, registration_status, boot_request, triggered)
		SELECT operator_id, key, upper(key), 'ocpp2.0.1', 'Pending', '{}',
			triggered::json
		FROM operator, (VALUES
			('none', '[]'),
			('two', '["Heartbeat", "NotifyReport"]')
		) AS state (key, triggered)`)

	err = Up(ctx, database)
	if err != nil {
		t.Fatalf("Up: %v", err)
	}

	for key, want := range map[string]string{
		"none": "[]",
		"two": `[{"once": false, "action": "Heartbeat", "accepted": true, ` +
			`"messageId": ""}, ` +
			`{"once": false, "action": "NotifyReport", "accepted": true, ` +
			`"messageId": ""}]`,
	} {
		var got string

		err := database.QueryRowContext(ctx, `
			SELECT triggered::jsonb FROM station_state
			WHERE identity_key = $1`, key,
		).Scan(&got)
		if err != nil || got != want {
			t.Errorf("%s: %s (%v), want %s", key, got, err, want)
		}
	}
}
