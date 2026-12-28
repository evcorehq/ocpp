package main

import (
	"context"
	"testing"
	"time"

	"github.com/evcorehq/ocppapi/gateway"
	"github.com/evcorehq/ocppqueue"
	"github.com/evcorehq/ocppqueue/memory"
	"google.golang.org/protobuf/proto"
)

const (
	// nodeBoot is the boot id of the gateway nodes that the tests play.
	nodeBoot = "0190a5c8-0000-7000-8000-000000000000"
	// nodeWait bounds the wait for a message of the core.
	nodeWait = 30 * time.Second
)

// testNode plays one gateway node on the queue.
type testNode struct {
	queue ocppqueue.Queue
	id    string
}

// opener returns the openQueue of a core that shares broker with the test.
func opener(broker *memory.Broker) openQueue {
	return func(context.Context, string) (ocppqueue.Queue, error) {
		return broker.Open(), nil
	}
}

// publish sends msg from the gateway node to the core.
func (n testNode) publish(t *testing.T, msg *gateway.GatewayMessage) {
	t.Helper()

	msg.GatewayId, msg.BootId = n.id, nodeBoot

	body, err := proto.Marshal(&gateway.CoreInput{
		Body: &gateway.CoreInput_GatewayMessage{GatewayMessage: msg},
	})
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	err = n.queue.Publish(
		t.Context(), gateway.CoreDestination, ocppqueue.Message{
			Key: gateway.StationKey(
				msg.GetOperatorSlug(), msg.GetStationId(),
			),
			Body: body,
		},
	)
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
}

// receive returns the next message of the core to the gateway node, without
// each FrameHandled: package link tests those.
func (n testNode) receive(t *testing.T) *gateway.CoreMessage {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), nodeWait)
	defer cancel()

	for {
		msg := n.take(ctx, t)
		if msg.GetFrameHandled() == nil {
			return msg
		}
	}
}

// take returns the next message of the core to the gateway node.
func (n testNode) take(
	ctx context.Context, t *testing.T,
) *gateway.CoreMessage {
	t.Helper()

	delivery, err := n.queue.Receive(
		ctx, gateway.NodeDestination(n.id, nodeBoot),
	)
	if err != nil {
		t.Fatalf("no message of the core: %v", err)
	}

	msg := new(gateway.CoreMessage)

	err = proto.Unmarshal(delivery.Message().Body, msg)
	if err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	err = delivery.Ack(ctx)
	if err != nil {
		t.Fatalf("Ack: %v", err)
	}

	return msg
}
