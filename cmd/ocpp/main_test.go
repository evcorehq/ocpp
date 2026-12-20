//go:build !functional && !integration

package main

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/evcorehq/ocpp/settings"
)

const databaseURL = "OCPP_DATABASE_URL"

func env(values map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		value, ok := values[key]

		return value, ok
	}
}

func TestRun_MissingDatabaseURL(t *testing.T) {
	t.Parallel()

	err := run(context.Background(), env(nil), io.Discard)
	if !errors.Is(err, settings.ErrMissing) {
		t.Errorf("run: error %v, want settings.ErrMissing", err)
	}
}

func TestRun_BadDatabaseURL(t *testing.T) {
	t.Parallel()

	err := run(context.Background(), env(map[string]string{
		databaseURL: "not a url",
	}), io.Discard)
	if err == nil {
		t.Error("run: no error with a bad database URL")
	}
}

func TestRun_DatabaseAway(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := run(ctx, env(map[string]string{
		databaseURL: "postgres://ocpp@127.0.0.1:1/ocpp",
	}), io.Discard)
	if err == nil {
		t.Error("run: no error with no database")
	}
}
