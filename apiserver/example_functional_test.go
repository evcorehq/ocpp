//go:build !unit && !integration

package apiserver_test

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"

	"github.com/evcorehq/ocpp/apiserver"
	"google.golang.org/grpc"
)

// Serve the services of a gRPC server as REST and MCP too, on one address.
func ExampleServer() {
	ctx := context.Background()

	// Register the services of ocppapi on the gRPC server.
	services := grpc.NewServer()

	server, err := apiserver.New(ctx, services, slog.Default())
	if err != nil {
		fmt.Println(err)

		return
	}

	listener, err := new(net.ListenConfig).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Println(err)

		return
	}

	served := make(chan error)

	go func() { served <- server.Serve(ctx, listener) }()

	request, err := http.NewRequestWithContext(
		ctx, http.MethodGet,
		"http://"+listener.Addr().String()+"/openapi.json", http.NoBody,
	)
	if err != nil {
		fmt.Println(err)

		return
	}

	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		fmt.Println(err)

		return
	}

	_ = answer.Body.Close()

	fmt.Println(answer.Status)

	// Stop: close the listener first, then let the open requests end.
	_ = listener.Close()

	server.Shutdown(ctx)
	fmt.Println(<-served)

	// Output:
	// 200 OK
	// <nil>
}
