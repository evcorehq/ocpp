// Package settings reads the settings of the core program.
//
// The engine has a closed list of settings (docs/adr/0022). Each one
// changes infrastructure, never protocol behaviour. The core reads these
// environment variables:
//
//	OCPP_DATABASE_URL        required: PostgreSQL 19 or later
//	OCPP_QUEUE_URL           keep it empty: the queue runs in PostgreSQL
//	OCPP_API_LISTEN_ADDRESS  gRPC, REST and MCP for the CSMS
//	OCPP_API_TOKEN           required: the secret of the CSMS for the APIs
//	OCPP_API_TLS_CERT_FILE   PEM certificate chain of the APIs; empty: no TLS
//	OCPP_API_TLS_KEY_FILE    PEM private key of that certificate
//	OCPP_DECIDER_ADDRESS     the CSMS Decider; empty: spec fallback
//	OCPP_LOG_LEVEL           debug, info, warn or error
//	OCPP_TELEMETRY_ENDPOINT  base URL of an OTLP/HTTP collector; empty: none
//	OCPP_TELEMETRY_PAYLOADS  true adds payloads and idTags to the traces;
//	                         default: false
//
// The core does not support NATS JetStream or Kafka yet, so it stops at the
// start when OCPP_QUEUE_URL has a value.
//
// The gateway settings (station listener, TLS, trusted CAs) belong to the
// gateway program. docs/design.md holds the full table.
package settings

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
)

// The environment variables of the core program.
const (
	envDatabaseURL       = "OCPP_DATABASE_URL"
	envQueueURL          = "OCPP_QUEUE_URL"
	envAPIListenAddress  = "OCPP_API_LISTEN_ADDRESS"
	envAPIToken          = "OCPP_API_TOKEN" //nolint:gosec // only the name
	envAPITLSCertFile    = "OCPP_API_TLS_CERT_FILE"
	envAPITLSKeyFile     = "OCPP_API_TLS_KEY_FILE"
	envDeciderAddress    = "OCPP_DECIDER_ADDRESS"
	envLogLevel          = "OCPP_LOG_LEVEL"
	envTelemetryEndpoint = "OCPP_TELEMETRY_ENDPOINT"
	envTelemetryPayloads = "OCPP_TELEMETRY_PAYLOADS"
)

// DefaultAPIListenAddress is the API listener address when
// OCPP_API_LISTEN_ADDRESS is empty.
//
// It is port 8080 on every interface, the common default of HTTP
// services. Stations connect to the gateway, on port 9000 by default.
const DefaultAPIListenAddress = ":8080"

// minTokenLength is the shortest API token: 32 characters, which is 128 random
// bits in hexadecimal form.
const minTokenLength = 32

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
	// APIToken is the secret that the CSMS sends with each request to the
	// APIs. It is required.
	APIToken string
	// APITLSCertFile and APITLSKeyFile name the PEM certificate chain and
	// the private key of the APIs. Both empty: the APIs have no TLS.
	APITLSCertFile string
	APITLSKeyFile  string
	// DeciderAddress is the address of the CSMS Decider service. Empty:
	// the engine sends the answer the spec defines for each message.
	DeciderAddress string
	// TelemetryEndpoint is the base URL of the OTLP/HTTP collector that takes
	// the traces, metrics and logs. Nil: the core sends none.
	TelemetryEndpoint *url.URL
	// TelemetryPayloads adds the payloads, with their idTags, and the arguments
	// of the queries to the traces. Passwords, tokens and keys show as "***"
	// (docs/adr/0038).
	TelemetryPayloads bool
	// LogLevel is the lowest level the core logs.
	LogLevel slog.Level
}

// Load reads the core settings through lookup, which has the signature of
// os.LookupEnv. It returns an error that wraps ErrMissing when
// OCPP_DATABASE_URL or OCPP_API_TOKEN is empty, and one that wraps ErrInvalid
// when:
//   - OCPP_API_TOKEN has fewer than 32 characters, or one that is not a
//     visible ASCII character
//   - only one of the two TLS files is set
//   - OCPP_LOG_LEVEL is not debug, info, warn or error
//   - OCPP_TELEMETRY_ENDPOINT is not an http or https URL with a host
func Load(lookup func(key string) (string, bool)) (Core, error) {
	get := func(key string) string {
		value, _ := lookup(key)

		return strings.TrimSpace(value)
	}

	core := Core{
		DatabaseURL:       get(envDatabaseURL),
		QueueURL:          get(envQueueURL),
		APIListenAddress:  get(envAPIListenAddress),
		APIToken:          get(envAPIToken),
		APITLSCertFile:    get(envAPITLSCertFile),
		APITLSKeyFile:     get(envAPITLSKeyFile),
		DeciderAddress:    get(envDeciderAddress),
		TelemetryEndpoint: nil,
		TelemetryPayloads: false,
		LogLevel:          slog.LevelInfo,
	}

	if core.DatabaseURL == "" {
		return Core{}, fmt.Errorf("%s: %w", envDatabaseURL, ErrMissing)
	}

	err := checkAPI(core)
	if err != nil {
		return Core{}, err
	}

	if core.APIListenAddress == "" {
		core.APIListenAddress = DefaultAPIListenAddress
	}

	level := get(envLogLevel)
	if level != "" {
		err = core.LogLevel.UnmarshalText([]byte(level))
		if err != nil {
			return Core{}, fmt.Errorf(
				"%s %q: %w", envLogLevel, level, ErrInvalid,
			)
		}
	}

	err = core.loadTelemetry(get)
	if err != nil {
		return Core{}, err
	}

	return core, nil
}

// loadTelemetry reads the settings of the telemetry with get.
func (c *Core) loadTelemetry(get func(string) string) error {
	var err error

	c.TelemetryEndpoint, err = collector(get(envTelemetryEndpoint))
	if err != nil {
		return err
	}

	c.TelemetryPayloads, err = payloads(get(envTelemetryPayloads))

	return err
}

// collector returns the URL of the telemetry collector, or nil when value is
// empty.
func collector(value string) (*url.URL, error) {
	if value == "" {
		return nil, nil //nolint:nilnil // There is no collector.
	}

	endpoint, err := url.Parse(value)
	if err != nil || endpoint.Host == "" ||
		(endpoint.Scheme != "http" && endpoint.Scheme != "https") {
		return nil, fmt.Errorf(
			"%s: want an http or https URL: %w",
			envTelemetryEndpoint, ErrInvalid,
		)
	}

	return endpoint, nil
}

// payloads reads the switch for payloads in the traces: "true", or "false" or
// nothing. Another value is an error, so that a slip records no payload.
func payloads(value string) (bool, error) {
	switch value {
	case "", "false":
		return false, nil
	case "true":
		return true, nil
	default:
		return false, fmt.Errorf("%s: want true or false: %w",
			envTelemetryPayloads, ErrInvalid)
	}
}

// checkAPI checks the token and the TLS files of the APIs.
func checkAPI(core Core) error {
	if core.APIToken == "" {
		return fmt.Errorf("%s: %w", envAPIToken, ErrMissing)
	}

	hidden := func(char rune) bool { return char <= ' ' || char > '~' }

	if len(core.APIToken) < minTokenLength ||
		strings.ContainsFunc(core.APIToken, hidden) {
		return fmt.Errorf(
			"%s: want at least %d visible ASCII characters: %w",
			envAPIToken, minTokenLength, ErrInvalid,
		)
	}

	if (core.APITLSCertFile == "") != (core.APITLSKeyFile == "") {
		return fmt.Errorf(
			"%s and %s: want both or none: %w",
			envAPITLSCertFile, envAPITLSKeyFile, ErrInvalid,
		)
	}

	return nil
}
