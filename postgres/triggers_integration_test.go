//go:build !unit && !functional

package postgres_test

import (
	"database/sql"
	"reflect"
	"strings"
	"testing"

	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/ocpp/postgres"
	"github.com/evcorehq/ocpp16/chargepoint"
	"github.com/evcorehq/ocpp16j"
	"github.com/evcorehq/ocpp16messages/bootnotification"
	"github.com/evcorehq/ocpp201/chargingstation"
	"github.com/evcorehq/ocpp201j"
	chargingstation21 "github.com/evcorehq/ocpp21/chargingstation"
	"github.com/evcorehq/ocpp21j"
	"github.com/evcorehq/testkit/testdb"
)

// saveOldTriggers writes the instructions of a station as a core of the version
// before migration 0015 does.
func saveOldTriggers(t *testing.T, database *sql.DB) {
	t.Helper()

	_, err := database.ExecContext(t.Context(),
		`UPDATE station_state SET triggered = '["Heartbeat"]'`)
	check(t, err)
}

// wantTriggers compares the instructions of a station.
func wantTriggers(t *testing.T, got, want any) {
	t.Helper()

	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestStore16_OldTriggers(t *testing.T) {
	t.Parallel()

	database := testdb.Pool(t)
	kept := postgres.NewStore16(database, operator.DefaultID)

	pending, _, err := chargepoint.New(identity).Boot(
		message[bootnotification.Req](t, bootReq),
		message[bootnotification.Conf](t, strings.Replace(
			bootConf, "Accepted", "Pending", oneRow,
		)),
	)
	check(t, err)
	check(t, kept.SaveChargePoint(t.Context(), pending))
	saveOldTriggers(t, database)

	got, err := kept.ChargePoint(t.Context(), identity)
	check(t, err)
	wantTriggers(t, got.Triggered(), []chargepoint.Instruction{{
		Message: chargepoint.Message{
			Action: ocpp16j.ActionHeartbeat, ConnectorId: nil,
		},
		MessageId: "", Once: false, Accepted: true, Done: nil,
	}})
}

func TestStore201_OldTriggers(t *testing.T) {
	t.Parallel()

	database := testdb.Pool(t)
	kept := postgres.NewStore201(database, operator.DefaultID)
	fill201(t, kept)
	saveOldTriggers(t, database)

	got, err := kept.ChargingStation(t.Context(), identity201(t, identity))
	check(t, err)
	wantTriggers(t, got.Triggered(), []chargingstation.Instruction{{
		Message: chargingstation.Message{
			Action: ocpp201j.ActionHeartbeat, RequestId: nil,
			EvseId: nil, ConnectorId: nil, CertificateType: "",
			TransactionId: nil, SeqNo: nil,
		},
		MessageId: "", Once: false, Accepted: true,
		Done: nil, Events: nil,
	}})
}

func TestStore21_OldTriggers(t *testing.T) {
	t.Parallel()

	database := testdb.Pool(t)
	kept := postgres.NewStore21(database, operator.DefaultID)
	fill21(t, kept)
	saveOldTriggers(t, database)

	got, err := kept.ChargingStation(t.Context(), identity21(t, identity))
	check(t, err)
	wantTriggers(t, got.Triggered(), []chargingstation21.Instruction{{
		Message: chargingstation21.Message{
			Action: ocpp21j.ActionHeartbeat, RequestId: nil,
			EvseId: nil, ConnectorId: nil, CertificateType: "",
			TransactionId: nil, SeqNo: nil,
		},
		MessageId: "", Once: false, Accepted: true,
		Done: nil, Events: nil,
		Connectors: nil,
	}})
}
