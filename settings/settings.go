// Package settings reads the settings of the core program.
//
// The engine has a closed list of settings (docs/adr/0022). Each one
// changes infrastructure, never protocol behaviour. The core reads these
// environment variables:
//
//	OCPP_DATABASE_URL        required: PostgreSQL 19 or later
//	OCPP_QUEUE_URL           NATS JetStream or Kafka; empty: PostgreSQL
//	OCPP_API_LISTEN_ADDRESS  gRPC, REST and MCP for the CSMS
//	OCPP_DECIDER_ADDRESS     the CSMS Decider; empty: spec fallback
//	OCPP_LOG_LEVEL           debug, info, warn or error
//	OCPP_TELEMETRY_ENDPOINT  where telemetry goes; empty: none
//
// The gateway settings (station listener, TLS, trusted CAs) belong to the
// gateway program. docs/design.md holds the full table.
package settings

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"
)

// The environment variables of the core program.
const (
	envDatabaseURL       = "OCPP_DATABASE_URL"
	envQueueURL          = "OCPP_QUEUE_URL"
	envAPIListenAddress  = "OCPP_API_LISTEN_ADDRESS"
	envDeciderAddress    = "OCPP_DECIDER_ADDRESS"
	envLogLevel          = "OCPP_LOG_LEVEL"
	envTelemetryEndpoint = "OCPP_TELEMETRY_ENDPOINT"
)

// DefaultAPIListenAddress is the API listener address when
// OCPP_API_LISTEN_ADDRESS is empty.
//
// It is port 8080 on every interface, the common default of HTTP
// services. Stations connect to the gateway, on port 9000 by default.
const DefaultAPIListenAddress = ":8080"

// ErrMissing reports that a required setting is empty.
var ErrMissing = errors.New("required setting is empty")

// ErrInvalid reports that a setting holds a value the core does not accept.
var ErrInvalid = errors.New("setting is not valid")

// Core holds the settings of the core program.
type Core struct {
	// DatabaseURL is the PostgreSQL connection URL. It is required.
	DatabaseURL string
	// QueueURL selects NATS JetStream or Kafka for the queue between
	// gateway and core. Empty: the queue runs in PostgreSQL.
	QueueURL string
	// APIListenAddress is where the core serves its APIs.
	APIListenAddress string
	// DeciderAddress is the address of the CSMS Decider service. Empty:
	// the engine sends the answer the spec defines for each message.
	DeciderAddress string
	// TelemetryEndpoint is where telemetry goes. Empty: no telemetry.
	TelemetryEndpoint string
	// LogLevel is the lowest level the core logs.
	LogLevel slog.Level
}

// Load reads the core settings through lookup, which has the signature of
// os.LookupEnv. It returns an error that wraps ErrMissing when
// OCPP_DATABASE_URL is empty, and one that wraps ErrInvalid when
// OCPP_LOG_LEVEL is not debug, info, warn or error.
func Load(lookup func(key string) (string, bool)) (Core, error) {
	get := func(key string) string {
		value, _ := lookup(key)

		return strings.TrimSpace(value)
	}

	core := Core{
		DatabaseURL:       get(envDatabaseURL),
		QueueURL:          get(envQueueURL),
		APIListenAddress:  get(envAPIListenAddress),
		DeciderAddress:    get(envDeciderAddress),
		TelemetryEndpoint: get(envTelemetryEndpoint),
		LogLevel:          slog.LevelInfo,
	}

	if core.DatabaseURL == "" {
		return Core{}, fmt.Errorf("%s: %w", envDatabaseURL, ErrMissing)
	}

	if core.APIListenAddress == "" {
		core.APIListenAddress = DefaultAPIListenAddress
	}

	level := get(envLogLevel)
	if level != "" {
		err := core.LogLevel.UnmarshalText([]byte(level))
		if err != nil {
			return Core{}, fmt.Errorf(
				"%s %q: %w", envLogLevel, level, ErrInvalid,
			)
		}
	}

	return core, nil
}
