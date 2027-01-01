//go:build !functional && !integration

package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/evcorehq/ocpp/session"
	"github.com/evcorehq/ocpp/settings"
	"github.com/evcorehq/ocppqueue/driver"
)

const (
	databaseURL = "OCPP_DATABASE_URL"
	queueURL    = "OCPP_QUEUE_URL"
	testQueue   = "redis://127.0.0.1:1/0"
	//nolint:gosec // only the name of the setting
	tokenSetting = "OCPP_API_TOKEN"
)

func TestRun_MissingDatabaseURL(t *testing.T) {
	t.Parallel()

	err := run(context.Background(), env(nil), io.Discard, driver.Open)
	if !errors.Is(err, settings.ErrMissing) {
		t.Errorf("run: error %v, want settings.ErrMissing", err)
	}
}

// The error of a database URL goes to the log, so it has no password.
func TestRun_BadDatabaseURL(t *testing.T) {
	t.Parallel()

	err := run(context.Background(), env(map[string]string{
		databaseURL:  "postgres://ocpp:RET-7@127.0.0.1:port/ocpp",
		queueURL:     testQueue,
		tokenSetting: apiToken,
	}), io.Discard, driver.Open)
	if err == nil {
		t.Fatal("run: no error with a bad database URL")
	}

	if strings.Contains(err.Error(), "RET-7") {
		t.Errorf("run: %v, want no password", err)
	}
}

// A password with a character that a URL must escape can end up in the host or
// the name of the database. The error goes to the log, so it shows no part of
// the password.
func TestOpenDatabase_hidesPassword(t *testing.T) {
	t.Parallel()

	for _, address := range []string{
		"postgres://ocpp:SEC@RET-7@127.0.0.1:1/ocpp",
		"postgres://ocpp:7/RET-7@127.0.0.1:1/ocpp",
		"postgres://ocpp:SEC/RET-7@127.0.0.1:1/ocpp",
		"postgres://ocpp:SEC%RET-7@127.0.0.1:1/ocpp",
		"postgres://ocpp:SEC/x?RET-7@127.0.0.1:1/ocpp",
		"postgres://ocpp:7/x?RET-7@127.0.0.1:1/ocpp",
		"postgres://ocpp:SEC@7/x?RET-7@127.0.0.1:1/ocpp",
		"postgres://127.0.0.1:1/ocpp?password=RET-7&sslmode=bad",
		"Postgres://ocpp:RET-7@127.0.0.1:1/ocpp",
		"host=127.0.0.1 user=ocpp password = RET-7 port=x",
	} {
		database, err := openDatabase(address, noRecord())
		if err == nil {
			err = errors.Join(database.PingContext(t.Context()), errNoFault)
		}

		if errors.Is(err, errNoFault) || strings.Contains(err.Error(), "SEC") ||
			strings.Contains(err.Error(), "RET-7") {
			t.Errorf("%s: %v", address, err)
		}
	}
}

// errNoFault says that a database could be opened.
var errNoFault = errors.New("no fault")

// An @ in the name of the database or in the folder of the socket is no part of
// a password.
func TestParseDatabase_at(t *testing.T) {
	t.Parallel()

	for address, want := range map[string]string{
		"postgres://ocpp@db/tenant%40region":          "db",
		"postgres://ocpp@/ocpp?host=/run/pg@instance": "/run/pg@instance",
		"host=/run/pg@instance user=ocpp dbname=ocpp": "/run/pg@instance",
		"host=db2 user=ocpp password=a://b@c":         "db2",
		"host=db user=ocpp dbname=tenant@region":      "db",
	} {
		config, err := parseDatabase(address)
		if err != nil {
			t.Errorf("%s: %v", address, err)

			continue
		}

		if config.Host != want {
			t.Errorf("%s: host %s, want %s", address, config.Host, want)
		}
	}
}

// warnings returns a logger that writes the warnings to the text.
func warnings() (*slog.Logger, *strings.Builder) {
	text := new(strings.Builder)
	options := new(slog.HandlerOptions)
	options.Level = slog.LevelWarn

	return slog.New(slog.NewTextHandler(text, options)), text
}

// The operator must know that the API token goes over the network in clear
// text.
func TestSecure_noTLS(t *testing.T) {
	t.Parallel()

	logger, text := warnings()

	var noFiles settings.Core

	_, err := secure(t.Context(), nil, noFiles, logger)
	if err != nil || !strings.Contains(text.String(), "the APIs have no TLS") {
		t.Errorf("error %v, log %q", err, text)
	}
}

// The queue delivers a message again after an error. Work that nobody can read
// stays unreadable, so it is dropped with a warning.
func TestWorkOf_handled(t *testing.T) {
	t.Parallel()

	logger, text := warnings()

	var config session.Config

	work := workOf(session.New(config), logger)

	err := work(t.Context(), "CS001", []byte("no JSON"))
	if err != nil || !strings.Contains(text.String(), "work of the core") {
		t.Errorf("error %v, log %q", err, text)
	}
}
