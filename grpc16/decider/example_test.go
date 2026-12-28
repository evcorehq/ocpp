//go:build !functional && !integration

package decider_test

import (
	"fmt"
	"time"

	"github.com/evcorehq/ocpp/grpc16/decider"
	port "github.com/evcorehq/ocpp16/decider"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// The engine connects to the CSMS's Decider service and uses the Client as
// its Decider port. Each call then gets a deadline from the caller, below
// the Charge Point's own timeout (ADR 0017).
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

	var csms port.Decider = decider.NewClient(conn, time.Now)

	fmt.Printf("%T\n", csms)
	// Output: *decider.Client
}
