package main

import (
	"context"
	"fmt"
	"net"

	"github.com/evcorehq/ocpp/settings"
	"github.com/evcorehq/ocppgateway"
	"github.com/evcorehq/ocppgateway/server"
	"github.com/evcorehq/ocppgateway/telemetry"
	"github.com/evcorehq/ocppqueue"
	"github.com/evcorehq/ocppqueue/memory"
)

// serveStations serves the stations until ctx ends. It calls listening once the
// stations can connect.
type serveStations func(ctx context.Context, listening func()) error

// gatewaysElsewhere is the serveStations of a large install: the stations
// connect to gateways that run apart from the core (ADR 0009).
func gatewaysElsewhere(ctx context.Context, listening func()) error {
	listening()
	<-ctx.Done()

	return nil
}

// gatewayLink joins the core to its gateways.
type gatewayLink struct {
	// queue is the side of the core.
	queue ocppqueue.Queue
	// stations serves the stations of this program.
	stations serveStations
}

// linkGateways opens the queue that config names. With a queue in memory, this
// program runs the only gateway too (ADR 0049).
func linkGateways(
	ctx context.Context,
	config settings.Core,
	lookup func(string) (string, bool),
	record *telemetry.Telemetry,
	open openQueue,
) (gatewayLink, error) {
	if !config.QueueInMemory() {
		queue, err := open(ctx, config.QueueURL)

		return gatewayLink{queue: queue, stations: gatewaysElsewhere}, err
	}

	gateway, err := ocppgateway.LoadStationSettings(func(key string) string {
		value, _ := lookup(key)

		return value
	})
	if err != nil {
		return gatewayLink{}, fmt.Errorf("settings: %w", err)
	}

	broker := memory.NewBroker()

	return gatewayLink{
		queue: broker.Open(),
		stations: ownGateway(broker, gateway, server.Options{
			Logger:         record.Logger(),
			TracerProvider: record.TracerProvider(),
			MeterProvider:  record.MeterProvider(),
			Listening:      nil,
		}),
	}, nil
}

// ownGateway returns the serveStations of a small install: a gateway in this
// program, which reaches the core through broker.
func ownGateway(
	broker *memory.Broker,
	config ocppgateway.Settings,
	options server.Options,
) serveStations {
	return func(ctx context.Context, listening func()) error {
		queue := broker.Open()
		defer queue.Close() //nolint:errcheck // a queue in memory has no fault

		// Each listener is open before the first call.
		options.Listening = func(net.Addr) { listening() }

		err := server.Serve(ctx, queue, config, options)
		if err != nil {
			return fmt.Errorf("gateway: %w", err)
		}

		return nil
	}
}
