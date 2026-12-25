//go:build !unit && !functional

package main

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/evcorehq/testkit/testdb"
	"github.com/jackc/pgx/v5/stdlib"
)

// startTimeout bounds the wait for the core to start.
const startTimeout = 30 * time.Second

// databaseURLSetting is the setting that names the database.
const databaseURLSetting = "OCPP_DATABASE_URL"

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

// createStation creates a station over REST, on the address that the core
// logged when it was ready.
func createStation(t *testing.T, logs string) {
	t.Helper()

	const (
		before = `"api_listen_address":"`
		after  = `"`
	)

	_, address, _ := strings.Cut(logs, before)
	address, _, _ = strings.Cut(address, after)

	request, err := http.NewRequestWithContext(
		t.Context(), http.MethodPost, "http://"+address+"/v1/stations",
		strings.NewReader(`{"stationId":"CP001"}`),
	)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}

	answer, err := new(http.Client).Do(request)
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

	go func() {
		done <- run(ctx, lookupOf(map[string]string{
			databaseURLSetting: address,
			apiAddressSetting:  "127.0.0.1:0",
		}), logs)
	}()

	select {
	case <-logs.ready:
	case err := <-done:
		t.Fatalf("run ended before the core was ready: %v", err)
	case <-time.After(startTimeout):
		t.Fatalf("core not ready after %v; logs %q", startTimeout, logs)
	}

	createStation(t, logs.String())
	cancel()

	err := <-done
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	if !strings.Contains(logs.String(), coreStopped) {
		t.Errorf("logs %q do not hold %q", logs.String(), coreStopped)
	}
}
