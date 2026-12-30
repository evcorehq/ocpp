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
	testToken    = "0123456789abcdef0123456789abcdef"
)

func env(values map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		value, ok := values[key]

		return value, ok
	}
}

func TestRun_MissingDatabaseURL(t *testing.T) {
	t.Parallel()

	err := run(context.Background(), env(nil), io.Discard, driver.Open)
	if !errors.Is(err, settings.ErrMissing) {
		t.Errorf("run: error %v, want settings.ErrMissing", err)
	}
}

func TestRun_BadDatabaseURL(t *testing.T) {
	t.Parallel()

	err := run(context.Background(), env(map[string]string{
		databaseURL:  "not a url",
		queueURL:     testQueue,
		tokenSetting: testToken,
	}), io.Discard, driver.Open)
	if err == nil {
		t.Error("run: no error with a bad database URL")
	}
}

func TestRun_DatabaseAway(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := run(ctx, env(map[string]string{
		databaseURL:  "postgres://ocpp@127.0.0.1:1/ocpp",
		queueURL:     testQueue,
		tokenSetting: testToken,
	}), io.Discard, driver.Open)
	if err == nil {
		t.Error("run: no error with no database")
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
