package main

import (
	"log/slog"
	"os"
	"testing"

	"github.com/evcorehq/ocpp/apiserver"
	"github.com/evcorehq/ocpp/migrations"
	"github.com/evcorehq/ocpp/operator"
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

// portsOf returns the ports of an engine that only record.
func portsOf(record apiserver.Telemetry, logger *slog.Logger) ports {
	return ports{
		stores: stores{
			Stations: nil, Routes: nil, Sessions: nil,
			OCPP16:  stores16{Store: nil, Events: nil},
			OCPP201: stores201{Store: nil, Events: nil},
			OCPP21:  stores21{Store: nil, Events: nil},
		},
		Deciders: nil, Slug: operator.DefaultSlug,
		Logger: logger, Record: record,
	}
}

// none returns no Decider.
//
//nolint:ireturn // the engine takes the interface D.
func none[D any]() D {
	var decider D

	return decider
}

// quiet returns a logger that writes nothing.
func quiet() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}
