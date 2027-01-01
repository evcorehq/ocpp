//go:build !unit && !integration

package main

import (
	"context"
	"testing"
	"time"

	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/ocppapi/gateway"
	deciderpb "github.com/evcorehq/ocppapi/ocpp16/decider"
	typespb "github.com/evcorehq/ocppapi/ocpp16/types"
	"github.com/evcorehq/ocppqueue/memory"
	"google.golang.org/grpc"
)

// slowDecider accepts each station, after slowAnswer.
type slowDecider struct {
	deciderpb.UnimplementedDeciderServiceServer
}

const (
	slowAnswer   = 4 * time.Second
	slowStations = 192
	slowInterval = 300
	slowID       = "0190a5c8-0000-7000-8000-000000000001"
	slowSlug     = "slow"
	// upgradeTimeout is how long the gateway waits for a ConnectResult before
	// it refuses the upgrade (ADR 0030 section 1).
	upgradeTimeout = 10 * time.Second
)

func (slowDecider) BootNotification(
	context.Context, *deciderpb.BootNotificationRequest,
) (*deciderpb.BootNotificationResponse, error) {
	time.Sleep(slowAnswer)

	return &deciderpb.BootNotificationResponse{
		Status:   typespb.RegistrationStatus_REGISTRATION_STATUS_ACCEPTED,
		Interval: slowInterval,
	}, nil
}

// 16 places stay free for the messages that ask no Decider (ADR 0048). The
// Connect of a station of another operator asks none, so one slow Decider must
// not delay it.
func TestCore_slowDecider(t *testing.T) {
	t.Parallel()

	broker := memory.NewBroker()
	node := testNode{queue: broker.Open(), id: gatewayID}
	startSlowCore(t, memoryConfig(broker.Open()))

	for number := range slowStations {
		connectTo(t, node, slowSlug, hungStation(number))
	}

	for number := range slowStations {
		frame := new(gateway.Frame)
		frame.Data = []byte(bootCall)

		boot := bareMessage(slowSlug, hungStation(number))
		boot.Body = &gateway.GatewayMessage_Frame{Frame: frame}
		node.publish(t, boot)
	}

	start := time.Now()

	connectTo(t, node, "", stationID)

	if took := time.Since(start); took >= upgradeTimeout {
		t.Errorf("a station of another operator waited %v, want less than %v",
			took, upgradeTimeout)
	}
}

// startSlowCore runs a core with an operator whose Decider is slow, and with
// the default one, which has none.
func startSlowCore(t *testing.T, config coreConfig) {
	t.Helper()

	listener := listen(t)
	server := grpc.NewServer()
	deciderpb.RegisterDeciderServiceServer(server, slowDecider{
		UnimplementedDeciderServiceServer: deciderpb.
			UnimplementedDeciderServiceServer{},
	})

	go func() { _ = server.Serve(listener) }()

	t.Cleanup(server.Stop)

	err := config.Operators.Create(t.Context(), operator.Operator{
		ID: slowID, Name: slowSlug, Slug: slowSlug,
		DeciderAddress: listener.Addr().String(),
	}, operator.HashToken(slowID))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	all := map[string]stores{
		operator.DefaultID: memoryStores(""), slowID: memoryStores(""),
	}
	addStation(t, all[operator.DefaultID], stationID)

	for number := range slowStations {
		addStation(t, all[slowID], hungStation(number))
	}

	shared := newSharedGate()
	config.Stores = func(id string) stores { return all[id] }
	config.Dial = func(address string) (deciders, func() error, error) {
		return dialDecider(shared, address)
	}

	runCore(t, newCore(config))
}
