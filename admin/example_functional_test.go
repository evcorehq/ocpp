//go:build !unit && !integration

package admin_test

import (
	"context"
	"fmt"

	"github.com/evcorehq/ocpp/admin"
	pb "github.com/evcorehq/ocppapi/admin"
	"github.com/evcorehq/ocppcore/registry"
)

// noGateway is the link to the gateway while no station is connected.
type noGateway struct{ stations *registry.Memory }

func (noGateway) Connected(
	context.Context, []string,
) (map[string]bool, error) {
	return map[string]bool{}, nil
}

func (g noGateway) Remove(ctx context.Context, stationID string) error {
	err := g.stations.Delete(ctx, stationID)
	if err != nil {
		return fmt.Errorf("remove station: %w", err)
	}

	return nil
}

// The CSMS creates a station on security profile 1 and gets its password once:
// in hexadecimal digits for OCPP 1.6, and as a text for OCPP 2.0.1 and 2.1.
func ExampleServer() {
	const (
		profile = 1
	)

	stations := new(registry.Memory)
	server := admin.NewServer(stations, noGateway{stations})

	created, err := server.CreateStation(
		context.Background(),
		&pb.CreateStationRequest{
			StationId:          "CS001",
			SecurityProfile:    profile,
			AuthorizationKey:   nil,
			BasicAuthPassword:  nil,
			CertificateSubject: nil,
		},
	)
	if err != nil {
		fmt.Println(err)

		return
	}

	fmt.Println(created.GetStation().GetStationId())
	fmt.Println(len(created.GetAuthorizationKey()))
	fmt.Println(len(created.GetBasicAuthPassword()))

	_, err = server.GetStation(
		context.Background(),
		&pb.GetStationRequest{StationId: "CS404"},
	)
	fmt.Println(err)
	// Output:
	// CS001
	// 40
	// 20
	// rpc error: code = NotFound desc = registry: "CS404": unknown station
}
