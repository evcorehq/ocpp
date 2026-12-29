//go:build !functional && !integration

package data_test

import (
	"context"
	"fmt"

	"github.com/evcorehq/ocpp/grpc21/data"
	"github.com/evcorehq/ocpp21/chargingstation"
	"github.com/evcorehq/ocpp21/memstore"
	"github.com/evcorehq/ocpp21j"
)

// The source answers from the store. The server of the Data API has one for
// each OCPP version.
func ExampleNewSource() {
	ctx := context.Background()
	memory := memstore.New()

	identity, err := ocpp21j.NewChargingStationIdentity("CS001")
	if err != nil {
		fmt.Println(err)

		return
	}

	err = memory.SaveChargingStation(ctx, chargingstation.New(identity))
	if err != nil {
		fmt.Println(err)

		return
	}

	response, err := data.NewSource(memory).State(ctx, "CS001")
	if err != nil {
		fmt.Println(err)

		return
	}

	fmt.Println(response.GetOcpp21().GetStationId())
	// Output: CS001
}
