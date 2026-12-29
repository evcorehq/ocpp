//go:build !functional && !integration

package events_test

import (
	"fmt"

	"github.com/evcorehq/ocpp/grpcapi/events"
	pb "github.com/evcorehq/ocppapi/events"
	"google.golang.org/grpc"
)

// The core serves the EventsService. The Log reads the outbox of its store.
func ExampleNewServer() {
	var log events.Log // the outbox of the store

	server := grpc.NewServer()
	pb.RegisterEventsServiceServer(server, events.NewServer(log))

	name := pb.EventsService_ServiceDesc.ServiceName
	_, served := server.GetServiceInfo()[name]
	fmt.Println(served)
	// Output: true
}
