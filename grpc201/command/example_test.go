//go:build !functional && !integration

package command_test

import (
	"fmt"

	"github.com/evcorehq/ocpp/grpc201/command"
	pb "github.com/evcorehq/ocppapi/ocpp201/command"
	"google.golang.org/grpc"
)

// The core serves the CommandService of OCPP 2.0.1. The Caller sends each
// CALL on the open session of the Charging Station and returns the answer.
func ExampleNewServer() {
	var caller command.Caller // the sessions of the core

	server := grpc.NewServer()
	pb.RegisterCommandServiceServer(server, command.NewServer(caller))

	name := pb.CommandService_ServiceDesc.ServiceName
	_, served := server.GetServiceInfo()[name]
	fmt.Println(served)
	// Output: true
}
