//go:build !functional && !integration

package data_test

import (
	"context"
	"fmt"

	"github.com/evcorehq/ocpp/grpc16/data"
	"github.com/evcorehq/ocpp16/chargepoint"
	"github.com/evcorehq/ocpp16/memstore"
	pb "github.com/evcorehq/ocppapi/ocpp16/data"
)

// The server answers from the store. A program registers it on its gRPC
// server with RegisterDataServiceServer.
func ExampleNewServer() {
	ctx := context.Background()
	memory := memstore.New()

	err := memory.SaveChargePoint(ctx, chargepoint.New("CP001"))
	if err != nil {
		fmt.Println(err)

		return
	}

	response, err := data.NewServer(memory).GetChargePoint(
		ctx, &pb.GetChargePointRequest{StationId: "CP001"},
	)
	if err != nil {
		fmt.Println(err)

		return
	}

	fmt.Println(response.GetChargePoint().GetStationId())
	// Output:
	// CP001
}
