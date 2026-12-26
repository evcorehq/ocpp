//go:build !unit && !integration

package apiserver_test

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"

	"github.com/evcorehq/ocpp/apiserver"
)

// Serve gRPC services as REST and MCP too, on one address.
func ExampleServer() {
	ctx := context.Background()

	// Each request must send this token. Take a random one, for example
	// from "openssl rand -hex 32".
	const token = "0123456789abcdef0123456789abcdef"

	// Register the services of ocppapi here.
	services := new(apiserver.Services)

	server, err := apiserver.New(
		ctx, services, apiserver.OneToken(token, services), slog.Default(),
		// The program gives its OpenTelemetry providers, or none.
		apiserver.Telemetry{Tracers: nil, Meters: nil, Payloads: false},
	)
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

	request.Header.Set("Authorization", "Bearer "+token)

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
