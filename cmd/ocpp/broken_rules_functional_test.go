//go:build !unit && !integration

package main

import (
	"strings"
	"testing"

	commandpb "github.com/evcorehq/ocppapi/command"
	"github.com/evcorehq/ocppapi/specjson"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// A CALL can break more than one rule of the spec. The CSMS reads each of them
// (ocpp21/dispatch: "The text of the error names the field and the ID of the
// rule").
func TestCore_NamesEveryBrokenRule(t *testing.T) {
	t.Parallel()

	for version, start := range map[string]func(*testing.T) fixture{
		ocpp201: newFixture201, ocpp21: newFixture21,
	} {
		t.Run(version, func(t *testing.T) {
			t.Parallel()
			namesEveryBrokenRule(t, start(t))
		})
	}
}

func namesEveryBrokenRule(t *testing.T, fix fixture) {
	t.Helper()

	// A ChargingStationMaxProfile has evseId 0 (K04.FR.03), and is not Relative
	// (K01.FR.38).
	const payload = `{"stationId":"` + stationID + `","evseId":1,` +
		`"chargingProfile":{"id":1,"stackLevel":0,` +
		`"chargingProfilePurpose":"ChargingStationMaxProfile",` +
		`"chargingProfileKind":"Relative","chargingSchedule":[{"id":1,` +
		`"chargingRateUnit":"A","chargingSchedulePeriod":[` +
		`{"startPeriod":0,"limit":16}]}]}}`

	fix.connect(t)

	request := new(commandpb.SetChargingProfileRequest)

	err := specjson.Unmarshal([]byte(payload), request)
	if err != nil {
		t.Fatal(err)
	}

	_, err = fix.command.SetChargingProfile(t.Context(), request)
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("got %v, want InvalidArgument", err)
	}

	for _, rule := range []string{"K04.FR.03", "K01.FR.38"} {
		if !strings.Contains(err.Error(), rule) {
			t.Errorf("got %v, without %s", err, rule)
		}
	}
}
