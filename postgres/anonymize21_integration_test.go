//go:build !unit && !functional

package postgres_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/ocpp/postgres"
	domain "github.com/evcorehq/ocpp21/events"
	"github.com/evcorehq/ocpp21j"
	"github.com/evcorehq/ocpp21messages/transactionevent"
	"github.com/evcorehq/ocppcore/registry"
	"github.com/evcorehq/testkit/testdb"
)

// personalMessages21 returns OCPP 2.1 requests that hold every kind of
// personal data that an event keeps.
func personalMessages21() map[ocpp21j.Action]string {
	return map[ocpp21j.Action]string{
		ocpp21j.ActionBootNotification: bootRequest21,
		ocpp21j.ActionTransactionEvent: `{"eventType":"Ended","seqNo":9,
			"timestamp":"2026-12-25T10:00:00Z","triggerReason":"Trigger",
			"transactionInfo":{"transactionId":"T1"},
			"costDetails":{"failureToCalculate":true,
			"failureReason":"secret",
			"totalCost":{"currency":"EUR","typeOfCost":"NormalCost",
			"total":{"exclTax":0}},
			"totalUsage":{"energy":0,"chargingTime":0,"idleTime":0}},
			"idToken":{"idToken":"DRIVER-7","type":"Central",
			"additionalInfo":[{"additionalIdToken":"FLEET-9","type":"f"}]},
			"meterValue":[{"timestamp":"2026-12-25T10:00:00Z",
			"sampledValue":[{"value":9,"signedMeterValue":{
			"signedMeterData":"secret","signingMethod":"","publicKey":"secret",
			"encodingMethod":"x"}}]}]}`,
		ocpp21j.ActionNotifyReport: fmt.Sprintf(reportRequest21,
			fmt.Sprintf(variable21, "SecurityCtrlr", "Identity", "secret")),
		ocpp21j.ActionSecurityEventNotification: `{"type":"Tampering",
			"timestamp":"2026-12-25T10:00:00Z","techInfo":"secret"}`,
		ocpp21j.ActionNotifyCustomerInformation: `{"data":"secret",
			"seqNo":0,"generatedAt":"2026-12-25T10:00:00Z","requestId":1}`,
		ocpp21j.ActionNotifySettlement: `{"pspRef":"secret",
			"status":"Settled","settlementAmount":9,
			"settlementTime":"2026-12-25T10:00:00Z","receiptId":"secret",
			"receiptUrl":"https://example.com/secret",
			"vatCompany":{"name":"secret","address1":"secret",
			"city":"secret","country":"secret"},"vatNumber":"secret"}`,
		ocpp21j.ActionBatterySwap: `{"eventType":"BatteryIn","requestId":1,
			"idToken":{"idToken":"DRIVER-7","type":"Central"},
			"batteryData":[{"evseId":1,"serialNumber":"secret","soC":9,
			"soH":9}]}`,
		ocpp21j.ActionNotifyPeriodicEventStream: `{"id":1,"pending":0,
			"basetime":"2026-12-25T10:00:00Z","data":[{"t":0,"v":"secret"}]}`,
	}
}

// Delete takes the personal data out of what a station of OCPP 2.1
// reported too, and removes its device model.
func TestStations_DeleteAnonymizes21(t *testing.T) {
	t.Parallel()

	ctx, database := t.Context(), testdb.Pool(t)
	kept, stations := postgres.NewStore21(database, operator.DefaultID),
		postgres.NewStations(database, operator.DefaultID)

	check(t, stations.Create(ctx, registry.New(identity)))
	fill21(t, kept)

	for action, request := range personalMessages21() {
		record := connected21(t)
		record.Event = domain.MessageReceived{
			Action: action, Request: json.RawMessage(request),
			Response: json.RawMessage(`{}`),
		}

		if action == ocpp21j.ActionBootNotification {
			record.Event = domain.MessageReceived{
				Action: action, Request: json.RawMessage(request),
				Response: json.RawMessage(bootConf),
			}
		}

		check(t, kept.SaveEvents(ctx, record))
	}

	messageID, err := ocpp21j.NewMessageId("m1")
	check(t, err)

	refused := connected21(t)
	refused.Event = domain.CallRefused{
		Action: ocpp21j.ActionAuthorize, MessageId: messageID,
		ErrorCode:        ocpp21j.ErrorCodeProtocolError,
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
		eventTable:            len(personalMessages21()) + oneRow,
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
func TestStations_DeleteKeepsNoToken21(t *testing.T) {
	t.Parallel()

	ctx, database := t.Context(), testdb.Pool(t)
	stations := postgres.NewStations(database, operator.DefaultID)

	check(t, stations.Create(ctx, registry.New(identity)))

	station := station21(t)
	store := postgres.NewStore21(database, operator.DefaultID)
	check(t, store.SaveChargingStation(ctx, station))
	check(t, store.SaveTransactionEvent(ctx, station.Identity(),
		request21[transactionevent.Request](t, `{"eventType":"Updated",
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

// The failureReason of costDetails is a free text of the station (OCPP 2.1,
// CostDetailsType). Delete takes it out of the events, so it takes it out of
// the transaction too (docs/adr/0033: the free texts go).
func TestStations_DeleteClearsFailureReason21(t *testing.T) {
	t.Parallel()

	ctx, database := t.Context(), testdb.Pool(t)
	stations := postgres.NewStations(database, operator.DefaultID)
	kept := postgres.NewStore21(database, operator.DefaultID)

	check(t, stations.Create(ctx, registry.New(identity)))

	for _, eventType := range []string{updated21, endedType} {
		check(t, kept.SaveTransactionEvent(ctx, identity21(t, identity),
			request21[transactionevent.Request](t, `{"eventType":"%s",
				"seqNo":1,"timestamp":"2026-12-25T10:00:00Z",
				"triggerReason":"RunningCost",
				"transactionInfo":{"transactionId":"T1"},
				"costDetails":{"failureToCalculate":true,
				"failureReason":"secret",
				"totalCost":{"currency":"EUR","typeOfCost":"NormalCost",
				"total":{"exclTax":0}},
				"totalUsage":{"energy":0,"chargingTime":0,"idleTime":0}}}`,
				eventType)))
	}

	check(t, stations.Delete(ctx, identity))
	wantNoSecrets(t, database, transactionTable)
	wantNoSecrets(t, database, transactionEventTable)
}
