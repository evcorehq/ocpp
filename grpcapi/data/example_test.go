//go:build !functional && !integration

package data_test

import (
	"fmt"

	"github.com/evcorehq/ocpp/grpc16/data"
	api "github.com/evcorehq/ocpp/grpcapi/data"
	"github.com/evcorehq/ocpp16/memstore"
	pb "github.com/evcorehq/ocppapi/data"
	"github.com/evcorehq/ocppapi/translate"
	"google.golang.org/grpc"
)

// The core serves the DataService with one source for each OCPP version.
func ExampleNewServer() {
	var versions api.Versions // the last connections of the stations

	sources := map[translate.Version]api.Source{
		translate.OCPP16: data.NewSource(memstore.New()),
	}

	server := grpc.NewServer()
	pb.RegisterDataServiceServer(server, api.NewServer(versions, sources))

	_, served := server.GetServiceInfo()[pb.DataService_ServiceDesc.ServiceName]
	fmt.Println(served)
	// Output: true
}
