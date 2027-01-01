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
	queueURL    = "redis://queue:6379/0"
	databaseURL = "postgres://db/ocpp"
	apiToken    = "0123456789abcdef0123456789abcdef"
	certFile    = "api.pem"
	keyFile     = "api-key.pem"
	ownAddress  = ":9090"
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
		envQueueURL:          queueURL,
		envAPIListenAddress:  ownAddress,
		envDeciderAddress:    "csms:7000",
		envLogLevel:          "debug",
		envTelemetryEndpoint: "http://otel:4318",
		envTelemetryPayloads: "true",
		envAllowProfile0:     "true",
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
		QueueURL:          queueURL,
		APIListenAddress:  ownAddress,
		DeciderAddress:    "csms:7000",
		TelemetryEndpoint: collector,
		TelemetryPayloads: true,
		AllowProfile0:     true,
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
		envQueueURL:    queueURL,
		envAPIToken:    apiToken,
	}))
	if err != nil {
		t.Fatalf("Load: unexpected error %v", err)
	}

	want := Core{
		DatabaseURL:       databaseURL,
		QueueURL:          queueURL,
		APIListenAddress:  DefaultAPIListenAddress,
		DeciderAddress:    "",
		TelemetryEndpoint: nil,
		TelemetryPayloads: false,
		AllowProfile0:     false,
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

// The core has one queue port, and its driver speaks to Redis and Valkey. The
// address can hold a password, so the error does not show it.
func TestLoad_QueueURL(t *testing.T) {
	t.Parallel()

	for address, want := range map[string]error{
		"":                             ErrMissing,
		"nats://queue:4222":            ErrInvalid,
		"redis://":                     ErrInvalid,
		"redis://:RET-7@queue:x":       ErrInvalid,
		"redis://:7/RET-7@queue/0":     ErrInvalid,
		"redis://:/RET-7@queue/0":      ErrInvalid,
		"redis://ocpp:7?RET-7@queue/0": ErrInvalid,
		"redis://:7#RET-7@queue/0":     ErrInvalid,
		"redis://:a%2Fb@queue/0":       nil,
		"rediss://queue:6379/0":        nil,

		// An @ in an option looks like the end of a password.
		"redis://queue/0?client_name=a@b":   ErrInvalid,
		"redis://queue/0?client_name=a%40b": nil,
		"unix:///run/q.sock":                nil,
		"memory://":                         nil,
		"memory://queue":                    ErrInvalid,
		"unix://:a%2Fb@/run/q@1.sock":       nil,
		"unix://:7/RET-7@/run/q.sock":       ErrInvalid,
		"unix://u:x@/RET-7@/q.sock":         ErrInvalid,
		"unix://":                           ErrInvalid,
	} {
		_, err := Load(lookupFrom(map[string]string{
			envDatabaseURL: databaseURL, envQueueURL: address,
			envAPIToken: apiToken,
		}))
		if !errors.Is(err, want) {
			t.Errorf("Load with %q: error %v, want %v", address, err, want)
		}

		if err != nil && strings.Contains(err.Error(), "RET-7") {
			t.Errorf("the error shows the password: %v", err)
		}
	}
}

func TestLoad_InvalidLogLevel(t *testing.T) {
	t.Parallel()

	// slog takes an offset, such as error+100, which hides every error.
	for _, level := range []string{"verbose", "error+100", "info-1"} {
		_, err := Load(lookupFrom(map[string]string{
			envDatabaseURL: databaseURL,
			envQueueURL:    queueURL,
			envAPIToken:    apiToken,
			envLogLevel:    level,
		}))
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("Load with %s: error %v, want ErrInvalid", level, err)
		}
	}
}

func TestLoad_LogLevels(t *testing.T) {
	t.Parallel()

	for level, want := range map[string]slog.Level{
		"debug": slog.LevelDebug, "Info": slog.LevelInfo,
		"warn": slog.LevelWarn, "ERROR": slog.LevelError,
	} {
		got, err := Load(lookupFrom(map[string]string{
			envDatabaseURL: databaseURL,
			envQueueURL:    queueURL,
			envAPIToken:    apiToken,
			envLogLevel:    level,
		}))
		if err != nil || got.LogLevel != want {
			t.Errorf("%s: %v, %v; want %v", level, got.LogLevel, err, want)
		}
	}
}

func TestLoad_MissingAPIToken(t *testing.T) {
	t.Parallel()

	_, err := Load(lookupFrom(map[string]string{
		envDatabaseURL: databaseURL, envQueueURL: queueURL,
	}))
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
			envDatabaseURL: databaseURL, envQueueURL: queueURL,
			envAPIToken: token,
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
			envDatabaseURL: databaseURL, envQueueURL: queueURL,
			envAPIToken: apiToken, name: certFile,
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
			envQueueURL:          queueURL,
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
			envQueueURL:          queueURL,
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
		envQueueURL:          queueURL,
		envAPIToken:          apiToken,
		envTelemetryPayloads: "yes",
	}))
	if !errors.Is(err, ErrInvalid) {
		t.Errorf("Load with yes: error %v, want ErrInvalid", err)
	}
}

// The health check finds the API with the same rules as the core.
func TestLocalAPI(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		given             map[string]string
		address, certFile string
	}{
		"default": {nil, DefaultAPIListenAddress, ""},
		"blanks around the values": {
			map[string]string{
				envAPIListenAddress: "\t" + ownAddress + "\n",
				envAPITLSCertFile:   certFile + "\n",
			},
			ownAddress, certFile,
		},
	} {
		address, file := LocalAPI(lookupFrom(test.given))
		if address != test.address || file != test.certFile {
			t.Errorf("%s: LocalAPI = %q, %q; want %q, %q",
				name, address, file, test.address, test.certFile)
		}
	}
}

// Only the exact address makes the program run its own gateway.
func TestCore_QueueInMemory(t *testing.T) {
	t.Parallel()

	for address, want := range map[string]bool{
		"memory://":          true,
		"redis://queue:6379": false,
	} {
		config, err := Load(lookupFrom(map[string]string{
			envDatabaseURL: databaseURL, envQueueURL: address,
			envAPIToken: apiToken,
		}))
		if err != nil {
			t.Fatalf("Load with %q: %v", address, err)
		}

		if got := config.QueueInMemory(); got != want {
			t.Errorf("QueueInMemory with %q = %t, want %t", address, got, want)
		}
	}
}
