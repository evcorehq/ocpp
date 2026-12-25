package main

import (
	"log/slog"
	"os"
	"testing"

	"github.com/evcorehq/ocpp/apiserver"
	"github.com/evcorehq/ocpp/migrations"
	"github.com/evcorehq/testkit/testdb"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	tracenoop "go.opentelemetry.io/otel/trace/noop"
)

// TestMain starts PostgreSQL 19 for the integration tests and migrates
// their template database with the core's migrations.
func TestMain(m *testing.M) { os.Exit(testdb.Run(m, migrations.Up)) }

// noRecord returns providers that record nothing.
func noRecord() apiserver.Telemetry {
	return apiserver.Telemetry{
		Tracers:  tracenoop.NewTracerProvider(),
		Meters:   metricnoop.NewMeterProvider(),
		Payloads: false,
	}
}

// quiet returns a logger that writes nothing.
func quiet() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}
