package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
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

// envAPICertFile is the setting with the certificate of the APIs.
const envAPICertFile = "OCPP_API_TLS_CERT_FILE"

// errNoCertificate reports a file without a PEM block.
var errNoCertificate = errors.New("holds no PEM certificate")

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

	certFile, _ := lookup(envAPICertFile)

	security, err := localSecurity(certFile)
	if err != nil {
		return err
	}

	conn, err := grpc.NewClient(
		target, grpc.WithTransportCredentials(security),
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

	block, _ := pem.Decode(content)
	if block == nil {
		return nil, fmt.Errorf(
			"healthcheck: %s: %w", certFile, errNoCertificate,
		)
	}

	certificate, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("healthcheck: API certificate: %w", err)
	}

	config := new(tls.Config)
	config.MinVersion = tls.VersionTLS12
	config.RootCAs = x509.NewCertPool()
	config.RootCAs.AddCert(certificate)
	config.Time = func() time.Time { return certificate.NotBefore }
	config.ServerName = hostOf(certificate)

	return credentials.NewTLS(config), nil
}

// hostOf returns a name that certificate is valid for.
func hostOf(certificate *x509.Certificate) string {
	for _, name := range certificate.DNSNames {
		// A certificate for *.example.com is valid for any.example.com.
		return strings.ReplaceAll(name, "*", "any")
	}

	for _, address := range certificate.IPAddresses {
		return address.String()
	}

	return ""
}
