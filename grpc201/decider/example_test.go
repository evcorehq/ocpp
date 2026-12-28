//go:build !functional && !integration

package decider_test

import (
	"fmt"

	"github.com/evcorehq/ocpp/grpc201/decider"
	port "github.com/evcorehq/ocpp201/decider"
	pb "github.com/evcorehq/ocppapi/ocpp201/decider"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// The engine connects to the DeciderService of the CSMS and uses the Client
// as its Decider port.
//
// The connection of the example has no TLS, so it is only for a CSMS inside
// the network of the engine. A CSMS outside of it needs TLS and a token
// (ADR 0040).
func ExampleNewClient() {
	conn, err := grpc.NewClient(
		"csms.example:50051",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		fmt.Println(err)

		return
	}

	defer func() { _ = conn.Close() }()

	var csms port.Decider = decider.NewClient(
		pb.NewDeciderServiceClient(conn),
	)

	fmt.Printf("%T\n", csms)
	// Output: *decider.Client
}
