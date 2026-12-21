package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/evcorehq/ocpp/settings"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

// healthTimeout bounds one health check.
const healthTimeout = 3 * time.Second

// localHost is the host the health check dials when the API listens on
// every interface.
const localHost = "localhost"

// errNotServing reports a core that answers but does not serve yet.
var errNotServing = errors.New("core is not serving")

// healthcheck asks the health service of the core on this host whether it
// serves. It reads the API address the same way the core does.
func healthcheck(
	ctx context.Context,
	lookup func(string) (string, bool),
) error {
	address, _ := lookup("OCPP_API_LISTEN_ADDRESS")
	if address == "" {
		address = settings.DefaultAPIListenAddress
	}

	target, err := dialTarget(address)
	if err != nil {
		return err
	}

	conn, err := grpc.NewClient(
		target, grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return fmt.Errorf("healthcheck: %w", err)
	}
	defer conn.Close() //nolint:errcheck // the process ends after this

	ctx, cancel := context.WithTimeout(ctx, healthTimeout)
	defer cancel()

	answer, err := healthpb.NewHealthClient(conn).Check(
		ctx, &healthpb.HealthCheckRequest{Service: ""},
	)
	if err != nil {
		return fmt.Errorf("healthcheck: %w", err)
	}

	if answer.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		return fmt.Errorf("%w: %s", errNotServing, answer.GetStatus())
	}

	return nil
}

// dialTarget returns the address to dial for a listen address: the same
// port, on localhost when the listen address names no host or every
// interface.
func dialTarget(listenAddress string) (string, error) {
	host, port, err := net.SplitHostPort(listenAddress)
	if err != nil {
		return "", fmt.Errorf("healthcheck: API address: %w", err)
	}

	ip := net.ParseIP(host)
	if host == "" || (ip != nil && ip.IsUnspecified()) {
		host = localHost
	}

	return net.JoinHostPort(host, port), nil
}
