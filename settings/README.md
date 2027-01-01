# settings

```go
import "github.com/evcorehq/ocpp/settings"
```

Package settings reads the settings of the core program.

The engine has a closed list of settings ([ADR
0022](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0022-closed-settings-list.md)).
Each one changes infrastructure, never protocol behaviour. The core reads these
environment variables:

```text
OCPP_DATABASE_URL        required: PostgreSQL 16 or later
OCPP_QUEUE_URL           required: the Redis or Valkey server; memory://
                         runs the gateway in this program too
OCPP_API_LISTEN_ADDRESS  gRPC, REST and MCP for the CSMS
OCPP_API_TOKEN           required: the secret of the CSMS for the APIs
OCPP_API_TLS_CERT_FILE   PEM certificate chain of the APIs; empty: no TLS
OCPP_API_TLS_KEY_FILE    PEM private key of that certificate
OCPP_DECIDER_ADDRESS     the CSMS Decider; empty: spec fallback
OCPP_LOG_LEVEL           debug, info, warn or error
OCPP_TELEMETRY_ENDPOINT  base URL of an OTLP/HTTP collector; empty: none
OCPP_TELEMETRY_PAYLOADS  true adds payloads and idTags to the traces;
                         default: false
OCPP_ALLOW_SECURITY_PROFILE_0
                         true lets stations of OCPP 2.0.1 and 2.1 connect
                         without security, for labs; default: false
```

The gateway settings (station listener, TLS, trusted CAs) belong to the gateway.
With memory://, the core program reads them too ([ADR
0049](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0049-small-install-in-one-program.md)),
with package ocppgateway. docs/design.md holds the full table.

## Example

```go
env := map[string]string{
    "OCPP_DATABASE_URL": "postgres://ocpp@localhost:5432/ocpp",
    "OCPP_QUEUE_URL":    "redis://localhost:6379/0",
    "OCPP_API_TOKEN":    "0123456789abcdef0123456789abcdef",
    "OCPP_LOG_LEVEL":    "warn",
}

core, err := settings.Load(func(key string) (string, bool) {
    value, ok := env[key]

    return value, ok
})
if err != nil {
    fmt.Println(err)

    return
}

fmt.Println(core.APIListenAddress)
fmt.Println(core.LogLevel)
fmt.Println(core.DeciderAddress == "")
```

Output:

```text
:8080
WARN
true
```

## Reference

| Name | What it is |
| --- | --- |
| [`LocalAPI`](https://pkg.go.dev/github.com/evcorehq/ocpp/settings#LocalAPI) | LocalAPI returns where the core of these settings serves its APIs, and the file with their certificate, or an empty name without TLS. |
| [`Core`](https://pkg.go.dev/github.com/evcorehq/ocpp/settings#Core) | Core holds the settings of the core program. |
| [`Load`](https://pkg.go.dev/github.com/evcorehq/ocpp/settings#Load) | Load reads the core settings through lookup, which has the signature of os.LookupEnv. |
| [`DefaultAPIListenAddress`](https://pkg.go.dev/github.com/evcorehq/ocpp/settings#DefaultAPIListenAddress) | DefaultAPIListenAddress is the API listener address when OCPP_API_LISTEN_ADDRESS is empty. |
| [`ErrInvalid`](https://pkg.go.dev/github.com/evcorehq/ocpp/settings#ErrInvalid) | ErrInvalid reports that a setting holds a value the core does not accept. |
| [`ErrMissing`](https://pkg.go.dev/github.com/evcorehq/ocpp/settings#ErrMissing) | ErrMissing reports that a required setting is empty. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp/settings).
This package is part of [`ocpp`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
