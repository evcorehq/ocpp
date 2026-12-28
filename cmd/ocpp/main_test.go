//go:build !functional && !integration

package main

import (
	"context"
	"errors"
	"io"
	"testing"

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
