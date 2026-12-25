//go:build !functional && !integration

package settings

import (
	"errors"
	"log/slog"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

const (
	databaseURL = "postgres://db/ocpp"
	apiToken    = "0123456789abcdef0123456789abcdef"
	certFile    = "api.pem"
	keyFile     = "api-key.pem"
)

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
		envTelemetryPayloads: "true",
		envAPIToken:          apiToken,
		envAPITLSCertFile:    certFile,
		envAPITLSKeyFile:     keyFile,
	}))
	if err != nil {
		t.Fatalf("Load: unexpected error %v", err)
	}

	collector, err := url.Parse("http://otel:4318")
	if err != nil {
		t.Fatal(err)
	}

	want := Core{
		DatabaseURL:       databaseURL,
		QueueURL:          "nats://queue:4222",
		APIListenAddress:  ":9090",
		DeciderAddress:    "csms:7000",
		TelemetryEndpoint: collector,
		TelemetryPayloads: true,
		APIToken:          apiToken,
		APITLSCertFile:    certFile,
		APITLSKeyFile:     keyFile,
		LogLevel:          slog.LevelDebug,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Load = %+v, want %+v", got, want)
	}
}

func TestLoad_Defaults(t *testing.T) {
	t.Parallel()

	got, err := Load(lookupFrom(map[string]string{
		envDatabaseURL: " " + databaseURL + " ",
		envAPIToken:    apiToken,
	}))
	if err != nil {
		t.Fatalf("Load: unexpected error %v", err)
	}

	want := Core{
		DatabaseURL:       databaseURL,
		QueueURL:          "",
		APIListenAddress:  DefaultAPIListenAddress,
		DeciderAddress:    "",
		TelemetryEndpoint: nil,
		TelemetryPayloads: false,
		APIToken:          apiToken,
		APITLSCertFile:    "",
		APITLSKeyFile:     "",
		LogLevel:          slog.LevelInfo,
	}
	if !reflect.DeepEqual(got, want) {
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
		envAPIToken:    apiToken,
		envLogLevel:    "verbose",
	}))
	if !errors.Is(err, ErrInvalid) {
		t.Errorf("Load: error %v, want ErrInvalid", err)
	}
}

func TestLoad_MissingAPIToken(t *testing.T) {
	t.Parallel()

	_, err := Load(lookupFrom(map[string]string{envDatabaseURL: databaseURL}))
	if !errors.Is(err, ErrMissing) {
		t.Errorf("Load: error %v, want ErrMissing", err)
	}
}

// A token that is easy to guess, or that a header cannot carry, is refused.
// The error does not show it.
func TestLoad_InvalidAPIToken(t *testing.T) {
	t.Parallel()

	for _, token := range []string{
		"0123456789abcdef0123456789abcde",
		"0123456789abcdef 0123456789abcdef",
		apiToken + "\u00e9",
	} {
		_, err := Load(lookupFrom(map[string]string{
			envDatabaseURL: databaseURL, envAPIToken: token,
		}))
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("Load with %q: error %v, want ErrInvalid", token, err)

			continue
		}

		if strings.Contains(err.Error(), token) {
			t.Errorf("the error shows the token: %v", err)
		}
	}
}

func TestLoad_TLSFilesTogether(t *testing.T) {
	t.Parallel()

	for _, name := range []string{envAPITLSCertFile, envAPITLSKeyFile} {
		_, err := Load(lookupFrom(map[string]string{
			envDatabaseURL: databaseURL, envAPIToken: apiToken, name: certFile,
		}))
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("Load with only %s: error %v, want ErrInvalid", name, err)
		}
	}
}

func TestLoad_InvalidTelemetryEndpoint(t *testing.T) {
	t.Parallel()

	for _, endpoint := range []string{
		"otel:4318", "grpc://otel:4317", "http://", "http://otel:port",
	} {
		_, err := Load(lookupFrom(map[string]string{
			envDatabaseURL:       databaseURL,
			envAPIToken:          apiToken,
			envTelemetryEndpoint: endpoint,
		}))
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("Load with %q: error %v, want ErrInvalid", endpoint, err)
		}
	}
}

// Only "true" turns the payloads on, and a slip stops the start.
func TestLoad_TelemetryPayloads(t *testing.T) {
	t.Parallel()

	for _, value := range []string{"", "false"} {
		got, err := Load(lookupFrom(map[string]string{
			envDatabaseURL:       databaseURL,
			envAPIToken:          apiToken,
			envTelemetryPayloads: value,
		}))
		if err != nil || got.TelemetryPayloads {
			t.Errorf("Load with %q: %v, %v; want no payloads",
				value, got.TelemetryPayloads, err)
		}
	}

	_, err := Load(lookupFrom(map[string]string{
		envDatabaseURL:       databaseURL,
		envAPIToken:          apiToken,
		envTelemetryPayloads: "yes",
	}))
	if !errors.Is(err, ErrInvalid) {
		t.Errorf("Load with yes: error %v, want ErrInvalid", err)
	}
}
