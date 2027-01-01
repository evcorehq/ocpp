//go:build !functional && !integration

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/evcorehq/ocpp/session"
	"github.com/evcorehq/ocpp/settings"
	"github.com/evcorehq/ocppqueue"
	"github.com/evcorehq/ocppqueue/driver"
	"github.com/evcorehq/ocppqueue/memory"
	"github.com/jackc/pgx/v5/pgconn"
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

func TestRun_DatabaseAway(t *testing.T) {
	t.Parallel()

	err := runAway(t.Context(), func(
		context.Context, string,
	) (ocppqueue.Queue, error) {
		return memory.NewBroker().Open(), nil
	})
	if _, isConnect := errors.AsType[*pgconn.ConnectError](err); !isConnect {
		t.Errorf("run: %v, want an error of the connection", err)
	}
}

// A signal to stop can come while the core still starts. That is no failure.
func TestRun_StopDuringStart(t *testing.T) {
	t.Parallel()

	for name, queue := range map[string]ocppqueue.Queue{
		"queue": nil, "database": memory.NewBroker().Open(),
	} {
		ctx, stop := context.WithCancel(t.Context())

		err := runAway(ctx, func(
			ctx context.Context, _ string,
		) (ocppqueue.Queue, error) {
			stop()

			if queue == nil {
				return nil, fmt.Errorf("queue: %w", ctx.Err())
			}

			return queue, nil
		})
		if err != nil {
			t.Errorf("%s: %v, want none after a stop", name, err)
		}
	}
}

// runAway runs the core with a database that does not answer.
func runAway(ctx context.Context, open openQueue) error {
	return run(ctx, env(map[string]string{
		databaseURL:  "postgres://ocpp@127.0.0.1:1/ocpp",
		queueURL:     testQueue,
		tokenSetting: testToken,
	}), io.Discard, open)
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
