package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"os"
	"time"

	"github.com/evcorehq/ocpp/settings"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

// healthTimeout bounds one health check.
const healthTimeout = 3 * time.Second

// localHost is the host the health check dials when the API listens on
// every interface.
const localHost = "localhost"

// errNoCertificate reports a file without a certificate in PEM.
var errNoCertificate = errors.New("holds no PEM certificate")

// errOtherCertificate reports a server with another certificate than the file.
var errOtherCertificate = errors.New(
	"healthcheck: the API has another certificate than its file",
)

// errNotServing reports a core that answers but does not serve yet.
var errNotServing = errors.New("core is not serving")

// healthcheck asks the health service of the core on this host whether it
// serves. It reads the API address the same way the core does.
func healthcheck(
	ctx context.Context,
	lookup func(string) (string, bool),
) error {
	address, certFile := settings.LocalAPI(lookup)

	target, err := dialTarget(address)
	if err != nil {
		return err
	}

	security, err := localSecurity(certFile)
	if err != nil {
		return err
	}

	conn, err := grpc.NewClient(
		target, grpc.WithTransportCredentials(security), grpc.WithNoProxy(),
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

// localSecurity returns the client side of an API with the certificate in
// certFile, or without TLS when it is empty. The server must have exactly this
// certificate, so its host name and its dates do not matter here: a health
// check says whether the core serves.
//
//nolint:ireturn // the credentials depend on the settings.
func localSecurity(certFile string) (credentials.TransportCredentials, error) {
	if certFile == "" {
		return insecure.NewCredentials(), nil
	}

	content, err := os.ReadFile(certFile) //nolint:gosec // a setting
	if err != nil {
		return nil, fmt.Errorf("healthcheck: API certificate: %w", err)
	}

	certificate := firstCertificate(content)
	if certificate == nil {
		return nil, fmt.Errorf(
			"healthcheck: %s: %w", certFile, errNoCertificate,
		)
	}

	config := new(tls.Config)
	config.MinVersion = tls.VersionTLS12
	// VerifyConnection compares the whole certificate instead.
	config.InsecureSkipVerify = true
	config.VerifyConnection = func(state tls.ConnectionState) error {
		// The handshake fails for a server without a certificate.
		if !bytes.Equal(state.PeerCertificates[ownCertificate].Raw,
			certificate) {
			return errOtherCertificate
		}

		return nil
	}

	return credentials.NewTLS(config), nil
}

// ownCertificate is the place of the certificate of a server in its chain.
const ownCertificate = 0

// firstCertificate returns the first certificate of a PEM file, which is the
// one that the core serves with. The file can have its key too. The result is
// nil when the file has no certificate.
func firstCertificate(content []byte) []byte {
	for {
		block, rest := pem.Decode(content)
		if block == nil {
			return nil
		}

		if block.Type == "CERTIFICATE" {
			return block.Bytes
		}

		content = rest
	}
}
