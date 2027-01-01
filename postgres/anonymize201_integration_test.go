//go:build !unit && !functional

package postgres_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/ocpp/postgres"
	domain "github.com/evcorehq/ocpp201/events"
	"github.com/evcorehq/ocpp201j"
	"github.com/evcorehq/ocpp201messages/transactionevent"
	"github.com/evcorehq/ocppcore/registry"
	"github.com/evcorehq/testkit/testdb"
)

// personalMessages201 returns OCPP 2.0.1 requests that hold every kind of
// personal data that an event keeps.
func personalMessages201() map[ocpp201j.Action]string {
	return map[ocpp201j.Action]string{
		ocpp201j.ActionBootNotification: bootRequest201,
		ocpp201j.ActionTransactionEvent: `{"eventType":"Ended","seqNo":9,
			"timestamp":"2026-12-25T10:00:00Z","triggerReason":"Trigger",
			"transactionInfo":{"transactionId":"T1"},
			"idToken":{"idToken":"DRIVER-7","type":"Central",
			"additionalInfo":[{"additionalIdToken":"FLEET-9","type":"f"}]},
			"meterValue":[{"timestamp":"2026-12-25T10:00:00Z",
			"sampledValue":[{"value":9,"signedMeterValue":{
			"signedMeterData":"secret","signingMethod":"","publicKey":"secret",
			"encodingMethod":"x"}}]}]}`,
		ocpp201j.ActionNotifyReport: fmt.Sprintf(reportRequest201,
			fmt.Sprintf(variable201, "SecurityCtrlr", "Identity", "secret")),
		ocpp201j.ActionSecurityEventNotification: `{"type":"Tampering",
			"timestamp":"2026-12-25T10:00:00Z","techInfo":"secret"}`,
		ocpp201j.ActionNotifyCustomerInformation: `{"data":"secret",
			"seqNo":0,"generatedAt":"2026-12-25T10:00:00Z","requestId":1}`,
	}
}

// Delete takes the personal data out of what a station of OCPP 2.0.1
// reported too, and removes its device model.
func TestStations_DeleteAnonymizes201(t *testing.T) {
	t.Parallel()

	ctx, database := t.Context(), testdb.Pool(t)
	kept, stations := postgres.NewStore201(database, operator.DefaultID),
		postgres.NewStations(database, operator.DefaultID)

	check(t, stations.Create(ctx, registry.New(identity)))
	fill201(t, kept)

	for action, request := range personalMessages201() {
		record := connected201(t)
		record.Event = domain.MessageReceived{
			Action: action, Request: json.RawMessage(request),
			Response: json.RawMessage(`{}`),
		}

		if action == ocpp201j.ActionBootNotification {
			record.Event = domain.MessageReceived{
				Action: action, Request: json.RawMessage(request),
				Response: json.RawMessage(bootConf),
			}
		}

		check(t, kept.SaveEvents(ctx, record))
	}

	messageID, err := ocpp201j.NewMessageId("m1")
	check(t, err)

	refused := connected201(t)
	refused.Event = domain.CallRefused{
		Action: ocpp201j.ActionAuthorize, MessageId: messageID,
		ErrorCode:        ocpp201j.ErrorCodeProtocolError,
		ErrorDescription: "secret: not allowed",
		Payload:          json.RawMessage(`{"idToken":"DRIVER-7"}`),
	}
	check(t, kept.SaveEvents(ctx, refused))

	check(t, stations.Delete(ctx, identity))

	for table, want := range map[string]int{
		stateTable:            oneRow,
		statusTable:           len("012"),
		valueTable:            len("012"),
		transactionTable:      len("123"),
		transactionEventTable: len("013"),
		"device_variable":     noRows,
		eventTable:            len(personalMessages201()) + oneRow,
	} {
		if got := len(rowsOf(t, database, table)); got != want {
			t.Errorf("%s has %d rows, want %d", table, got, want)
		}

		wantNoSecrets(t, database, table)
	}

	wantRESTEvents(t, database, `"value":9}]`)
}

// A token of type NoAuthorization is empty. Delete keeps it so, and gives it no
// pseudonym (C02.FR.01).
func TestStations_DeleteKeepsNoToken201(t *testing.T) {
	t.Parallel()

	ctx, database := t.Context(), testdb.Pool(t)
	stations := postgres.NewStations(database, operator.DefaultID)

	check(t, stations.Create(ctx, registry.New(identity)))

	station := station201(t)
	store := postgres.NewStore201(database, operator.DefaultID)
	check(t, store.SaveChargingStation(ctx, station))
	check(t, store.SaveTransactionEvent(ctx, station.Identity(),
		request201[transactionevent.Request](t, `{"eventType":"Updated",
			"seqNo":1,"timestamp":"2026-12-25T10:00:00Z",
			"triggerReason":"RemoteStart",
			"transactionInfo":{"transactionId":"T1"},
			"idToken":{"idToken":"","type":"NoAuthorization"}}`)))
	check(t, stations.Delete(ctx, identity))

	rows := rowsOf(t, database, "transaction_event")
	if len(rows) != oneRow || !strings.Contains(
		rows[noRows], `""idtoken"":""""`,
	) {
		t.Errorf("the token is not empty: %s", rows)
	}
}
