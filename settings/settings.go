// Package settings reads the settings of the core program.
//
// The engine has a closed list of settings ([ADR 0022]). Each one changes
// infrastructure, never protocol behaviour. The core reads these environment
// variables:
//
//	OCPP_DATABASE_URL        required: PostgreSQL 16 or later
//	OCPP_QUEUE_URL           required: the Redis or Valkey server; memory://
//	                         runs the gateway in this program too
//	OCPP_API_LISTEN_ADDRESS  gRPC, REST and MCP for the CSMS
//	OCPP_API_TOKEN           required: the secret of the CSMS for the APIs
//	OCPP_API_TLS_CERT_FILE   PEM certificate chain of the APIs; empty: no TLS
//	OCPP_API_TLS_KEY_FILE    PEM private key of that certificate
//	OCPP_DECIDER_ADDRESS     the CSMS Decider; empty: spec fallback
//	OCPP_LOG_LEVEL           debug, info, warn or error
//	OCPP_TELEMETRY_ENDPOINT  base URL of an OTLP/HTTP collector; empty: none
//	OCPP_TELEMETRY_PAYLOADS  true adds payloads and idTags to the traces;
//	                         default: false
//	OCPP_ALLOW_SECURITY_PROFILE_0
//	                         true lets stations of OCPP 2.0.1 and 2.1 connect
//	                         without security, for labs; default: false
//
// The gateway settings (station listener, TLS, trusted CAs) belong to the
// gateway. With memory://, the core program reads them too ([ADR 0049]), with
// package ocppgateway. docs/design.md holds the full table.
//
// [ADR 0022]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0022-closed-settings-list.md
// [ADR 0049]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0049-small-install-in-one-program.md
package settings

import (
	"cmp"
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
	envAllowProfile0     = "OCPP_ALLOW_SECURITY_PROFILE_0"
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

// memoryQueue is the address of the queue that the program keeps in its memory.
const memoryQueue = "memory://"

// wrapSetting wraps the error of a setting with its name.
const wrapSetting = "%s: %w"

// ErrMissing reports that a required setting is empty.
var ErrMissing = errors.New("required setting is empty")

// ErrInvalid reports that a setting holds a value the core does not accept.
var ErrInvalid = errors.New("setting is not valid")

// Core holds the settings of the core program.
type Core struct {
	// DatabaseURL is the PostgreSQL connection URL. It is required.
	DatabaseURL string
	// QueueURL is the address of the queue server between the gateway and
	// the core: Redis or Valkey, as redis://, rediss:// with TLS, or
	// unix:// for a Unix socket. It is required, and the gateway must use
	// the same server. Or it is memory://: see QueueInMemory.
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
	// AllowProfile0 lets stations of OCPP 2.0.1 and 2.1 connect on security
	// profile 0, for labs. The spec does not consider that a valid
	// implementation (docs/adr/0047).
	AllowProfile0 bool
	// LogLevel is the lowest level the core logs.
	LogLevel slog.Level
}

// Load reads the core settings through lookup, which has the signature of
// os.LookupEnv. It returns an error that wraps ErrMissing when
// OCPP_DATABASE_URL, OCPP_QUEUE_URL or OCPP_API_TOKEN is empty, and one that
// wraps ErrInvalid when:
//   - OCPP_QUEUE_URL is not memory://, a redis or rediss URL with a host, or a
//     unix URL with a path
//   - OCPP_API_TOKEN has fewer than 32 characters, or one that is not a
//     visible ASCII character
//   - only one of the two TLS files is set
//   - OCPP_LOG_LEVEL is not debug, info, warn or error
//   - OCPP_TELEMETRY_ENDPOINT is not an http or https URL with a host
//   - OCPP_TELEMETRY_PAYLOADS or OCPP_ALLOW_SECURITY_PROFILE_0 is not true,
//     false or empty
func Load(lookup func(key string) (string, bool)) (Core, error) {
	get := trimmed(lookup)

	core := Core{
		DatabaseURL:       get(envDatabaseURL),
		QueueURL:          get(envQueueURL),
		APIListenAddress:  "",
		APIToken:          get(envAPIToken),
		APITLSCertFile:    get(envAPITLSCertFile),
		APITLSKeyFile:     get(envAPITLSKeyFile),
		DeciderAddress:    get(envDeciderAddress),
		TelemetryEndpoint: nil,
		TelemetryPayloads: false,
		AllowProfile0:     false,
		LogLevel:          slog.LevelInfo,
	}

	err := core.check()
	if err != nil {
		return Core{}, err
	}

	core.APIListenAddress = listenAddress(get)

	err = core.loadLogLevel(get(envLogLevel))
	if err != nil {
		return Core{}, err
	}

	err = core.loadTelemetry(get)
	if err != nil {
		return Core{}, err
	}

	core.AllowProfile0, err = toggle(get, envAllowProfile0)
	if err != nil {
		return Core{}, err
	}

	return core, nil
}

// QueueInMemory reports whether the program keeps the queue in its memory. It
// then also runs the gateway, because no other program can reach that queue
// (docs/adr/0049).
func (c *Core) QueueInMemory() bool {
	return c.QueueURL == memoryQueue
}

// LocalAPI returns where the core of these settings serves its APIs, and the
// file with their certificate, or an empty name without TLS. The health check
// needs only these two, so it asks for no other setting. The lookup is the one
// of [Load].
//
//nolint:revive // the comment names the results.
func LocalAPI(lookup func(key string) (string, bool)) (string, string) {
	get := trimmed(lookup)

	return listenAddress(get), get(envAPITLSCertFile)
}

// trimmed returns the function that reads one setting through lookup.
func trimmed(lookup func(string) (string, bool)) func(string) string {
	return func(key string) string {
		value, _ := lookup(key)

		return strings.TrimSpace(value)
	}
}

// listenAddress returns the address of the API listener.
func listenAddress(get func(string) string) string {
	return cmp.Or(get(envAPIListenAddress), DefaultAPIListenAddress)
}

// loadLogLevel reads the log level. Nothing keeps the default.
func (c *Core) loadLogLevel(level string) error {
	switch strings.ToLower(level) {
	case "":
		// Keep the default.
	case "debug":
		c.LogLevel = slog.LevelDebug
	case "info":
		c.LogLevel = slog.LevelInfo
	case "warn":
		c.LogLevel = slog.LevelWarn
	case "error":
		c.LogLevel = slog.LevelError
	default:
		return fmt.Errorf("%s %q: %w", envLogLevel, level, ErrInvalid)
	}

	return nil
}

// loadTelemetry reads the settings of the telemetry with get.
func (c *Core) loadTelemetry(get func(string) string) error {
	var err error

	c.TelemetryEndpoint, err = collector(get(envTelemetryEndpoint))
	if err != nil {
		return err
	}

	c.TelemetryPayloads, err = toggle(get, envTelemetryPayloads)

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

// toggle reads the switch with the name key: "true", or "false" or nothing.
// Another value is an error, so that a slip turns nothing on.
func toggle(get func(string) string, key string) (bool, error) {
	switch get(key) {
	case "", "false":
		return false, nil
	case "true":
		return true, nil
	default:
		return false, fmt.Errorf("%s: want true or false: %w", key, ErrInvalid)
	}
}

// check checks the settings that the core cannot start without.
func (c *Core) check() error {
	if c.DatabaseURL == "" {
		return fmt.Errorf(wrapSetting, envDatabaseURL, ErrMissing)
	}

	err := checkQueue(c.QueueURL)
	if err != nil {
		return err
	}

	return checkAPI(*c)
}

// checkQueue checks the address of the queue server. The address can hold a
// password, so no error repeats it.
func checkQueue(address string) error {
	switch address {
	case "":
		return fmt.Errorf(wrapSetting, envQueueURL, ErrMissing)
	case memoryQueue:
		return nil
	}

	server, err := url.Parse(address)
	if err != nil || !isQueue(server) {
		return fmt.Errorf("%s: want memory://, redis://, rediss:// or "+
			"unix://, with %%2F for a / and %%3F for a ? in the password, "+
			"and %%40 for an @ in an option: %w",
			envQueueURL, ErrInvalid)
	}

	return nil
}

// isQueue reports whether server names a queue server: a host, or the file of
// a Unix socket.
func isQueue(server *url.URL) bool {
	switch server.Scheme {
	case "redis", "rediss":
		// An @ after the host is the end of a password with a / or a ? that is
		// not escaped. The driver would show it in an error.
		return server.Host != "" && !strings.Contains(
			server.Path+server.RawQuery+server.Fragment, "@",
		)
	case "unix":
		// A socket has no host. What looks like one is the start of a password
		// with a / that is not escaped, and so is a folder that ends with an @.
		return server.Host == "" && server.Path != "" &&
			!strings.Contains(server.Path, "@/")
	default:
		return false
	}
}

// checkAPI checks the token and the TLS files of the APIs.
func checkAPI(core Core) error {
	if core.APIToken == "" {
		return fmt.Errorf(wrapSetting, envAPIToken, ErrMissing)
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
