//go:build !unit && !integration

package admin_test

import (
	"context"
	"fmt"

	pb "github.com/evcorehq/ocppapi/admin"
)

// The CSMS creates a station on security profile 1 and gets its password
// once. The password is 16 to 20 bytes in hexadecimal.
func ExampleServer() {
	server, _ := newServer()

	created, err := server.CreateStation(
		context.Background(),
		&pb.CreateStationRequest{
			StationId:          stationID,
			SecurityProfile:    basicProfile,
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
	fmt.Println(len(created.GetAuthorizationKey()) >= len(givenKey))

	_, err = server.GetStation(
		context.Background(),
		&pb.GetStationRequest{StationId: "CS404"},
	)
	fmt.Println(err)
	// Output:
	// CS001
	// true
	// rpc error: code = NotFound desc = registry: "CS404": unknown station
}
