//go:build !unit && !integration

package main

import (
	"context"
	"errors"
	"net"
	"syscall"
	"testing"

	"github.com/coder/websocket"
	"github.com/evcorehq/ocpp/settings"
	"github.com/evcorehq/ocppgateway"
	"github.com/evcorehq/ocppgateway/server"
	"github.com/evcorehq/ocppqueue/memory"
)

// loopbackGateway returns the settings of a gateway that listens on address.
func loopbackGateway(address string) ocppgateway.Settings {
	config := new(ocppgateway.Settings)
	config.GatewayID = gatewayID
	config.StationListenAddress = address

	return *config
}

// gatewayOptions returns options that give ready the address of the gateway.
func gatewayOptions(ready chan<- string) server.Options {
	options := new(server.Options)
	options.Logger = listening("address", ready)

	return *options
}

// A small install is one program: a station connects to it and gets its
// answers, and the stop closes the connection with 1001, as RFC 6455 section
// 7.4.1 has it for a server that goes down.
func TestServe_OwnGateway(t *testing.T) {
	t.Parallel()

	broker := memory.NewBroker()
	ready := make(chan string, oneResult)
	running := startProgramOn(t, broker, ownGateway(
		broker, loopbackGateway(loopback), gatewayOptions(ready),
	))

	conn := dialStation(t, <-ready, stationID, running.create(t, basicAuth))
	wantBoot(t, conn)

	running.stop()

	_, _, err := conn.Read(t.Context())
	if websocket.CloseStatus(err) != websocket.StatusGoingAway {
		t.Errorf("Read after the stop: %v, want close code 1001", err)
	}

	err = <-running.ended
	if err != nil {
		t.Errorf("serve: %v", err)
	}
}

// Without an address for the stations the program is of no use, so it ends.
func TestServe_OwnGatewayAddressInUse(t *testing.T) {
	t.Parallel()

	taken, err := new(net.ListenConfig).Listen(t.Context(), "tcp", loopback)
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	defer taken.Close() //nolint:errcheck // the test is over

	broker := memory.NewBroker()
	running := startProgramOn(t, broker, ownGateway(
		broker, loopbackGateway(taken.Addr().String()),
		gatewayOptions(make(chan string, oneResult)),
	))

	err = <-running.ended
	if !errors.Is(err, syscall.EADDRINUSE) {
		t.Errorf("serve: %v, want EADDRINUSE", err)
	}
}

// Only a small install reads the settings of the gateway.
func TestLinkGateways_Settings(t *testing.T) {
	t.Parallel()

	lookup := env(map[string]string{
		ocppgateway.EnvTLSCertFile: "only-the-certificate.pem",
	})
	open := opener(memory.NewBroker())

	for address, want := range map[string]error{
		"memory://": ocppgateway.ErrInvalidSettings,
		queueServer: nil,
	} {
		config := new(settings.Core)
		config.QueueURL = address

		_, err := linkGateways(context.Background(), *config, lookup, nil, open)
		if !errors.Is(err, want) {
			t.Errorf("linkGateways with %s: %v, want %v", address, err, want)
		}
	}
}
