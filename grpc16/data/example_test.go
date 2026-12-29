//go:build !functional && !integration

package data_test

import (
	"context"
	"fmt"

	"github.com/evcorehq/ocpp/grpc16/data"
	"github.com/evcorehq/ocpp16/chargepoint"
	"github.com/evcorehq/ocpp16/memstore"
)

// The source answers from the store. The server of the Data API has one for
// each OCPP version.
func ExampleNewSource() {
	ctx := context.Background()
	memory := memstore.New()

	err := memory.SaveChargePoint(ctx, chargepoint.New("CP001"))
	if err != nil {
		fmt.Println(err)

		return
	}

	response, err := data.NewSource(memory).State(ctx, "CP001")
	if err != nil {
		fmt.Println(err)

		return
	}

	fmt.Println(response.GetOcpp16().GetStationId())
	// Output:
	// CP001
}
