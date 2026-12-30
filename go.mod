module github.com/evcorehq/ocpp

go 1.26.0

toolchain go1.26.12

require (
	github.com/coder/websocket v1.8.17
	github.com/evcorehq/ocpp16 v0.3.1-0.20261230123638-d0d284545806
	github.com/evcorehq/ocpp16j v1.2.2-0.20261230134555-999662c0671a
	github.com/evcorehq/ocpp16messages v1.3.2-0.20261230121551-9c4e6e77fcef
	github.com/evcorehq/ocpp16types v1.2.2-0.20261230084050-bbd6d8fb4e62
	github.com/evcorehq/ocpp201 v0.6.1-0.20261230123710-e421f942c4f3
	github.com/evcorehq/ocpp201j v1.2.2-0.20261230134621-52ea96787dbf
	github.com/evcorehq/ocpp201messages v1.1.2-0.20261230121547-80f7acfd3130
	github.com/evcorehq/ocpp201types v1.2.2-0.20261230122916-7f7b2df9970c
	github.com/evcorehq/ocpp21 v0.6.1-0.20261230123706-ce8e87b1cce8
	github.com/evcorehq/ocpp21j v1.2.1-0.20261230134559-5be71029a280
	github.com/evcorehq/ocpp21messages v1.2.1-0.20261230120252-beeaaa37142b
	github.com/evcorehq/ocpp21types v1.1.2-0.20261230084539-b0a70a5491c8
	github.com/evcorehq/ocppapi v0.9.1-0.20261230122301-7a8eb92bedf1
	github.com/evcorehq/ocppcore v0.5.1-0.20261230131142-c658da747792
	github.com/evcorehq/ocppgateway v0.2.1-0.20261230084844-67357dc232ec
	github.com/evcorehq/ocppqueue v0.1.1-0.20261230084042-7d3a293fe469
	github.com/evcorehq/ocppsecurity v0.2.1-0.20261230083616-f9b8705e6be8
	github.com/evcorehq/ocppws v0.3.1-0.20261230083244-7905b59b8460
	github.com/evcorehq/testkit v0.1.1-0.20261230084046-b882943144b2
	github.com/golang-migrate/migrate/v4 v4.20.1
	github.com/grpc-ecosystem/grpc-gateway/v2 v2.35.0
	github.com/jackc/pgx/v5 v5.14.0
	github.com/modelcontextprotocol/go-sdk v1.9.1
	go.opentelemetry.io/otel/sdk v1.48.0
	go.opentelemetry.io/otel/sdk/metric v1.48.0
	go.opentelemetry.io/proto/otlp v1.12.0
	golang.org/x/text v0.45.0
	google.golang.org/grpc v1.86.0
	google.golang.org/protobuf v1.36.12
)

require (
	dario.cat/mergo v1.0.2 // indirect
	github.com/Azure/go-ansiterm v0.0.0-20261006220739-8c912ac31dd4 // indirect
	github.com/Microsoft/go-winio v0.6.2 // indirect
	github.com/cenkalti/backoff/v4 v4.3.0 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/containerd/errdefs v1.0.0 // indirect
	github.com/containerd/errdefs/pkg v0.3.0 // indirect
	github.com/containerd/log v0.1.0 // indirect
	github.com/containerd/platforms v0.2.1 // indirect
	github.com/cpuguy83/dockercfg v0.3.2 // indirect
	github.com/distribution/reference v0.6.0 // indirect
	github.com/docker/go-connections v0.8.2 // indirect
	github.com/docker/go-units v0.5.0 // indirect
	github.com/ebitengine/purego v0.10.1 // indirect
	github.com/felixge/httpsnoop v1.1.0 // indirect
	github.com/go-logr/logr v1.4.4 // indirect
	github.com/go-logr/stdr v1.2.2 // indirect
	github.com/go-ole/go-ole v1.3.0 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/klauspost/compress v1.21.0 // indirect
	github.com/lufia/plan9stats v0.0.0-20260330125221-c963978e514e // indirect
	github.com/magiconair/properties v1.18.12 // indirect
	github.com/moby/docker-image-spec v1.3.1 // indirect
	github.com/moby/go-archive v0.3.3 // indirect
	github.com/moby/moby/api v1.56.1 // indirect
	github.com/moby/moby/client v0.6.2 // indirect
	github.com/moby/patternmatcher v0.6.1 // indirect
	github.com/moby/sys/sequential v0.7.0 // indirect
	github.com/moby/sys/user v0.4.1 // indirect
	github.com/moby/sys/userns v0.1.0 // indirect
	github.com/moby/term v0.5.2 // indirect
	github.com/opencontainers/go-digest v1.0.0 // indirect
	github.com/opencontainers/image-spec v1.1.1 // indirect
	github.com/power-devops/perfstat v0.0.0-20240221224432-82ca36839d55 // indirect
	github.com/shirou/gopsutil/v4 v4.26.6 // indirect
	github.com/sirupsen/logrus v1.9.4 // indirect
	github.com/stretchr/testify v1.12.1 // indirect
	github.com/testcontainers/testcontainers-go v0.45.0
	github.com/testcontainers/testcontainers-go/modules/postgres v0.45.0 // indirect
	github.com/tklauser/go-sysconf v0.4.0 // indirect
	github.com/tklauser/numcpus v0.12.0 // indirect
	github.com/yusufpapurcu/wmi v1.2.4 // indirect
	go.opentelemetry.io/auto/sdk v1.2.2 // indirect
	go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp v0.69.0 // indirect
	go.opentelemetry.io/otel v1.48.0
	go.opentelemetry.io/otel/metric v1.48.0
	go.opentelemetry.io/otel/trace v1.48.0
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/crypto v0.61.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
)

require (
	github.com/cenkalti/backoff/v7 v7.0.3 // indirect
	github.com/google/jsonschema-go v0.4.3 // indirect
	github.com/jackc/pgerrcode v0.0.0-20220416144525-469b46aa5efa // indirect
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/puddle/v2 v2.2.4 // indirect
	github.com/redis/go-redis/v9 v9.24.1 // indirect
	github.com/segmentio/asm v1.1.3 // indirect
	github.com/segmentio/encoding v0.5.4 // indirect
	github.com/yosida95/uritemplate/v3 v3.0.2 // indirect
	go.opentelemetry.io/contrib/bridges/otelslog v0.21.1 // indirect
	go.opentelemetry.io/contrib/instrumentation/runtime v0.73.0 // indirect
	go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp v0.24.0 // indirect
	go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp v1.48.0 // indirect
	go.opentelemetry.io/otel/exporters/otlp/otlptrace v1.48.0 // indirect
	go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp v1.48.0 // indirect
	go.opentelemetry.io/otel/log v1.48.0 // indirect
	go.opentelemetry.io/otel/metric/x v0.70.0 // indirect
	go.opentelemetry.io/otel/sdk/log v1.48.0 // indirect
	go.opentelemetry.io/proto/slim/otlp v1.11.1 // indirect
	go.uber.org/atomic v1.12.0 // indirect
	golang.org/x/net v0.65.0 // indirect
	golang.org/x/oauth2 v0.37.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/time v0.15.0 // indirect
	google.golang.org/genproto/googleapis/api v0.0.0-20261214173527-5f09e1c32006 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20261208174415-ec42e8b014cb // indirect
)

tool github.com/evcorehq/ocppgateway/cmd/ocpp-gateway
