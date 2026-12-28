//go:build !functional && !integration

package data_test

import (
	"context"
	"fmt"

	"github.com/evcorehq/ocpp/grpc201/data"
	"github.com/evcorehq/ocpp201/chargingstation"
	"github.com/evcorehq/ocpp201/memstore"
	"github.com/evcorehq/ocpp201j"
	pb "github.com/evcorehq/ocppapi/ocpp201/data"
)

// The server answers from the store. A program registers it on its gRPC
// server with RegisterDataServiceServer.
func ExampleNewServer() {
	ctx := context.Background()
	memory := memstore.New()

	identity, err := ocpp201j.NewChargingStationIdentity("CS001")
	if err != nil {
		fmt.Println(err)

		return
	}

	err = memory.SaveChargingStation(ctx, chargingstation.New(identity))
	if err != nil {
		fmt.Println(err)

		return
	}

	response, err := data.NewServer(memory).GetChargingStation(
		ctx, &pb.GetChargingStationRequest{StationId: "CS001"},
	)
	if err != nil {
		fmt.Println(err)

		return
	}

	fmt.Println(response.GetChargingStation().GetStationId())
	// Output: CS001
}
