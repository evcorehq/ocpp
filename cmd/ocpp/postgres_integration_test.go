//go:build !unit && !functional

package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/evcorehq/ocppqueue/memory"
	"github.com/evcorehq/testkit/testdb"
	"github.com/jackc/pgx/v5/stdlib"
)

// startTimeout bounds the wait for the core to start.
const startTimeout = 30 * time.Second

// databaseURLSetting is the setting that names the database.
const databaseURLSetting = "OCPP_DATABASE_URL"

// queueURLSetting is the setting that names the queue server.
const queueURLSetting = "OCPP_QUEUE_URL"

// apiAddressSetting is the setting of the API address. The test takes a
// free loopback port.
const apiAddressSetting = "OCPP_API_LISTEN_ADDRESS"

// lookupOf returns a lookup function over values, in place of
// os.LookupEnv.
func lookupOf(values map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		value, ok := values[key]

		return value, ok
	}
}

// errNotPgx reports a database/sql connection that pgx does not hold.
var errNotPgx = errors.New("not a pgx connection")

const (
	// apiToken and apiHost are the token and the host name of the API.
	apiToken = "0123456789abcdef0123456789abcdef"
	apiHost  = "api.example.com"
	// ownerOnly is the mode of a file that only its owner reads.
	ownerOnly = 0o600

	coreReady   = "core ready"
	coreStopped = "core stopped"
)

// databaseURLOf returns the URL of the database that db is connected to, for
// the OCPP_DATABASE_URL setting.
func databaseURLOf(t *testing.T, db *sql.DB) string {
	t.Helper()

	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatalf("connect: %v", err)
	}

	defer func() { _ = conn.Close() }()

	var address string

	err = conn.Raw(func(driverConn any) error {
		pgxConn, ok := driverConn.(*stdlib.Conn)
		if !ok {
			return fmt.Errorf("%w: %T", errNotPgx, driverConn)
		}

		config := pgxConn.Conn().Config()
		address = (&url.URL{
			Scheme: "postgres",
			User:   url.UserPassword(config.User, config.Password),
			Host: net.JoinHostPort(
				config.Host, strconv.Itoa(int(config.Port)),
			),
			Path:        "/" + config.Database,
			RawQuery:    "sslmode=disable",
			Opaque:      "",
			Fragment:    "",
			RawPath:     "",
			RawFragment: "",
			ForceQuery:  false,
			OmitHost:    false,
		}).String()

		return nil
	})
	if err != nil {
		t.Fatalf("read connection settings: %v", err)
	}

	return address
}

// readyWriter keeps the core's logs and closes ready at the first write
// that holds coreReady.
type readyWriter struct {
	ready chan struct{}
	logs  bytes.Buffer
	mu    sync.Mutex
	once  sync.Once
}

func (w *readyWriter) Write(line []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if bytes.Contains(line, []byte(coreReady)) {
		w.once.Do(func() { close(w.ready) })
	}

	written, err := w.logs.Write(line)
	if err != nil {
		return written, fmt.Errorf("keep logs: %w", err)
	}

	return written, nil
}

func (w *readyWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.logs.String()
}

// writePEM writes one PEM block to a new file and returns its name.
func writePEM(t *testing.T, kind string, content []byte) string {
	t.Helper()

	name := filepath.Join(t.TempDir(), "file.pem")
	block := &pem.Block{Type: kind, Headers: nil, Bytes: content}

	err := os.WriteFile(name, pem.EncodeToMemory(block), ownerOnly)
	if err != nil {
		t.Fatal(err)
	}

	return name
}

// apiCertificate makes a certificate for the host api.example.com. It returns
// the certificate and the settings with its two files.
func apiCertificate(
	t *testing.T,
) (*x509.Certificate, map[string]string) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	template := new(x509.Certificate)
	template.SerialNumber = big.NewInt(oneResult)
	template.NotBefore = time.Now().Add(-time.Hour)
	template.NotAfter = time.Now().Add(time.Hour)
	template.DNSNames = []string{apiHost}

	encoded, err := x509.CreateCertificate(
		rand.Reader, template, template, key.Public(), key,
	)
	if err != nil {
		t.Fatal(err)
	}

	certificate, err := x509.ParseCertificate(encoded)
	if err != nil {
		t.Fatal(err)
	}

	secret, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}

	return certificate, map[string]string{
		envAPICertFile:          writePEM(t, "CERTIFICATE", encoded),
		"OCPP_API_TLS_KEY_FILE": writePEM(t, "PRIVATE KEY", secret),
	}
}

// apiAddress returns the address that the core logged when it was ready.
func apiAddress(logs string) string {
	const (
		before = `"api_listen_address":"`
		after  = `"`
	)

	_, address, _ := strings.Cut(logs, before)
	address, _, _ = strings.Cut(address, after)

	return address
}

// createStation creates a station over REST with TLS, on the address of the
// API.
func createStation(
	t *testing.T, address string, certificate *x509.Certificate,
) {
	t.Helper()

	transport := new(http.Transport)
	transport.TLSClientConfig = new(tls.Config)
	transport.TLSClientConfig.ServerName = apiHost
	transport.TLSClientConfig.RootCAs = x509.NewCertPool()
	transport.TLSClientConfig.RootCAs.AddCert(certificate)

	client := new(http.Client)
	client.Transport = transport

	request, err := http.NewRequestWithContext(
		t.Context(), http.MethodPost, "https://"+address+"/v1/stations",
		strings.NewReader(`{"stationId":"CP001"}`),
	)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}

	request.Header.Set("Authorization", "Bearer "+apiToken)

	answer, err := client.Do(request)
	if err != nil {
		t.Fatalf("CreateStation: %v", err)
	}
	defer answer.Body.Close() //nolint:errcheck // the test reads no body.

	if answer.StatusCode != http.StatusOK {
		t.Errorf("CreateStation: %s, want 200 OK", answer.Status)
	}
}

// The core migrates a real PostgreSQL 19 database, reports that it is
// ready, and stops when its context ends.
func TestRun_PostgreSQL(t *testing.T) {
	t.Parallel()

	address := databaseURLOf(t, testdb.Pool(t))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	logs := &readyWriter{
		ready: make(chan struct{}),
		logs:  bytes.Buffer{},
		mu:    sync.Mutex{},
		once:  sync.Once{},
	}
	done := make(chan error, oneResult)

	certificate, config := apiCertificate(t)
	config[databaseURLSetting] = address
	config[queueURLSetting] = "redis://queue:6379/0"
	config[apiAddressSetting] = "127.0.0.1:0"
	config["OCPP_API_TOKEN"] = apiToken

	open := opener(memory.NewBroker())

	go func() { done <- run(ctx, lookupOf(config), logs, open) }()

	select {
	case <-logs.ready:
	case err := <-done:
		t.Fatalf("run ended before the core was ready: %v", err)
	case <-time.After(startTimeout):
		t.Fatalf("core not ready after %v; logs %q", startTimeout, logs)
	}

	listening := apiAddress(logs.String())
	createStation(t, listening, certificate)

	err := healthcheck(ctx, lookupOf(map[string]string{
		apiAddressSetting: listening,
		envAPICertFile:    config[envAPICertFile],
	}))
	if err != nil {
		t.Error(err)
	}

	cancel()

	err = <-done
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	if !strings.Contains(logs.String(), coreStopped) {
		t.Errorf("logs %q do not hold %q", logs.String(), coreStopped)
	}
}
