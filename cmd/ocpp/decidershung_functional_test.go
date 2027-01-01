//go:build !unit && !integration

package main

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/ocppapi/gateway"
	deciderpb "github.com/evcorehq/ocppapi/ocpp16/decider"
	"github.com/evcorehq/ocppcore/registry"
	"github.com/evcorehq/ocppqueue/memory"
	"google.golang.org/grpc"
)

const (
	// hungDeciders is how many Deciders hang. Their calls together could take
	// every receiver.
	hungDeciders = receivers / maxDeciderCalls
	// hungStations is how many stations each of their operators has.
	hungStations = receivers
	// hungMargin is the time that the work itself may take.
	hungMargin = 2 * time.Second
)

// hangingDecider takes every question, and answers none.
type hangingDecider struct {
	deciderpb.UnimplementedDeciderServiceServer
}

// BootNotification implements [deciderpb.DeciderServiceServer].
func (hangingDecider) BootNotification(
	ctx context.Context, _ *deciderpb.BootNotificationRequest,
) (*deciderpb.BootNotificationResponse, error) {
	<-ctx.Done()

	return nil, ctx.Err() //nolint:wrapcheck // gRPC reads the status.
}

// Two Deciders hang while all their stations boot, as after a power cut. The
// station of another operator waits deciderPatience at most (ADR 0017).
func TestCore_hungDeciders(t *testing.T) {
	t.Parallel()

	broker := memory.NewBroker()
	node := testNode{queue: broker.Open(), id: gatewayID}
	slugs := startHungCore(t, memoryConfig(broker.Open()))

	for _, slug := range slugs {
		for number := range hungStations {
			connectTo(t, node, slug, hungStation(number))
		}
	}

	for number := range hungStations {
		for _, slug := range slugs {
			frame := new(gateway.Frame)
			frame.Data = []byte(bootCall)

			boot := bareMessage(slug, hungStation(number))
			boot.Body = &gateway.GatewayMessage_Frame{Frame: frame}
			node.publish(t, boot)
		}
	}

	start := time.Now()

	connectTo(t, node, "", stationID)

	took := time.Since(start)
	if took > deciderPatience+hungMargin {
		t.Errorf("another operator waited %v, want %v at most",
			took, deciderPatience)
	}
}

// startHungCore runs a core with hungDeciders operators whose Decider hangs,
// and returns their slugs.
func startHungCore(t *testing.T, config coreConfig) []string {
	t.Helper()

	all := map[string]stores{operator.DefaultID: memoryStores("")}
	addStation(t, all[operator.DefaultID], stationID)

	slugs := make([]string, hungDeciders)
	for index := range slugs {
		operatorID := fmt.Sprintf("0190a5c8-0000-7000-8000-%012d", index)
		slugs[index] = fmt.Sprintf("hung%d", index)
		all[operatorID] = memoryStores("")

		err := config.Operators.Create(t.Context(), operator.Operator{
			ID: operatorID, Name: slugs[index],
			Slug: operator.Slug(slugs[index]), DeciderAddress: loopback,
		}, operator.HashToken(operatorID))
		if err != nil {
			t.Fatalf("Create: %v", err)
		}

		for number := range hungStations {
			addStation(t, all[operatorID], hungStation(number))
		}
	}

	config.Stores = func(id string) stores { return all[id] }
	config.Dial = dialHung(t)
	runCore(t, newCore(config))

	return slugs
}

// dialHung returns a dial function that gives every operator with an address a
// Decider of its own that hangs.
func dialHung(
	t *testing.T,
) func(string) (deciders, func() error, error) {
	t.Helper()

	shared := newSharedGate()

	return func(address string) (deciders, func() error, error) {
		if address == "" {
			return noDecider("")
		}

		listener := listen(t)
		server := grpc.NewServer()
		deciderpb.RegisterDeciderServiceServer(server, hangingDecider{
			UnimplementedDeciderServiceServer: deciderpb.
				UnimplementedDeciderServiceServer{},
		})

		go func() { _ = server.Serve(listener) }()

		t.Cleanup(server.Stop)

		return dialDecider(shared, listener.Addr().String())
	}
}

// runCore serves composed until the test ends.
func runCore(t *testing.T, composed *core) {
	t.Helper()

	ctx, stop := context.WithCancel(t.Context())
	ended := make(chan error)

	go func() { ended <- composed.serve(ctx) }()

	t.Cleanup(func() {
		stop()

		err := <-ended
		if err != nil {
			t.Errorf("serve: %v", err)
		}

		composed.operators.close()
	})
}

func addStation(t *testing.T, all stores, station string) {
	t.Helper()

	err := all.Stations.Create(t.Context(), registry.New(station))
	if err != nil {
		t.Fatalf("Create %s: %v", station, err)
	}
}

func hungStation(number int) string {
	return fmt.Sprintf("CP%03d", number)
}

func bareMessage(slug, station string) *gateway.GatewayMessage {
	message := new(gateway.GatewayMessage)
	message.OperatorSlug = slug
	message.StationId = station
	message.ConnectionId = connID
	message.Subprotocol = ocpp16

	return message
}

// connectTo connects station, and skips the answers to other messages until the
// core accepts it.
func connectTo(t *testing.T, node testNode, slug, station string) {
	t.Helper()

	connect := new(gateway.Connect)
	connect.Subprotocols = []string{ocpp16}

	message := bareMessage(slug, station)
	message.Subprotocol = ""
	message.Body = &gateway.GatewayMessage_Connect{Connect: connect}
	node.publish(t, message)

	for {
		result := node.receive(t).GetConnectResult()
		if result == nil {
			continue
		}

		if result.GetAccepted() == nil {
			t.Fatalf("the core refused %s", station)
		}

		return
	}
}
