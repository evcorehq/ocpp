//go:build !functional && !integration

package settings

import (
	"errors"
	"log/slog"
	"testing"
)

const databaseURL = "postgres://db/ocpp"

func lookupFrom(values map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		value, ok := values[key]

		return value, ok
	}
}

func TestLoad_AllSettings(t *testing.T) {
	t.Parallel()

	got, err := Load(lookupFrom(map[string]string{
		envDatabaseURL:       databaseURL,
		envQueueURL:          "nats://queue:4222",
		envAPIListenAddress:  ":9090",
		envDeciderAddress:    "csms:7000",
		envLogLevel:          "debug",
		envTelemetryEndpoint: "http://otel:4318",
	}))
	if err != nil {
		t.Fatalf("Load: unexpected error %v", err)
	}

	want := Core{
		DatabaseURL:       databaseURL,
		QueueURL:          "nats://queue:4222",
		APIListenAddress:  ":9090",
		DeciderAddress:    "csms:7000",
		TelemetryEndpoint: "http://otel:4318",
		LogLevel:          slog.LevelDebug,
	}
	if got != want {
		t.Errorf("Load = %+v, want %+v", got, want)
	}
}

func TestLoad_Defaults(t *testing.T) {
	t.Parallel()

	got, err := Load(lookupFrom(map[string]string{
		envDatabaseURL: " " + databaseURL + " ",
	}))
	if err != nil {
		t.Fatalf("Load: unexpected error %v", err)
	}

	want := Core{
		DatabaseURL:       databaseURL,
		QueueURL:          "",
		APIListenAddress:  DefaultAPIListenAddress,
		DeciderAddress:    "",
		TelemetryEndpoint: "",
		LogLevel:          slog.LevelInfo,
	}
	if got != want {
		t.Errorf("Load = %+v, want %+v", got, want)
	}
}

func TestLoad_MissingDatabaseURL(t *testing.T) {
	t.Parallel()

	_, err := Load(lookupFrom(map[string]string{envDatabaseURL: "  "}))
	if !errors.Is(err, ErrMissing) {
		t.Errorf("Load: error %v, want ErrMissing", err)
	}
}

func TestLoad_InvalidLogLevel(t *testing.T) {
	t.Parallel()

	_, err := Load(lookupFrom(map[string]string{
		envDatabaseURL: databaseURL,
		envLogLevel:    "verbose",
	}))
	if !errors.Is(err, ErrInvalid) {
		t.Errorf("Load: error %v, want ErrInvalid", err)
	}
}
