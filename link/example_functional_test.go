//go:build !unit && !integration

package link_test

import (
	"context"
	"fmt"

	"github.com/evcorehq/ocpp/link"
	"github.com/evcorehq/ocpp/registry"
	"github.com/evcorehq/ocppapi/gateway"
)

// printQueue prints each message the server publishes.
type printQueue struct{}

func (printQueue) Receive(
	ctx context.Context,
) (*gateway.GatewayMessage, error) {
	<-ctx.Done()

	return nil, fmt.Errorf("receive: %w", ctx.Err())
}

func (printQueue) Publish(
	_ context.Context,
	gatewayID string,
	msg *gateway.CoreMessage,
) error {
	switch {
	case msg.GetConnectResult() != nil:
		fmt.Printf("to %s: accepted %q\n", gatewayID,
			msg.GetConnectResult().GetAccepted().GetSubprotocol())
	case msg.GetSend() != nil:
		fmt.Printf("to %s: send %s\n", gatewayID, msg.GetSend().GetData())
	default:
		fmt.Printf("to %s: close\n", gatewayID)
	}

	return nil
}

// echoEngine stands in for a version engine. It sends each frame back.
type echoEngine struct {
	server *link.Server
}

func (echoEngine) Open(context.Context, link.Conn) error   { return nil }
func (echoEngine) Closed(context.Context, link.Conn) error { return nil }

func (e echoEngine) Frame(
	ctx context.Context,
	conn link.Conn,
	data []byte,
) error {
	err := e.server.Send(ctx, conn, data)
	if err != nil {
		return fmt.Errorf("echo: %w", err)
	}

	return nil
}

func ExampleServer() {
	server := &link.Server{
		Queue:        printQueue{},
		Registry:     &registry.Memory{},
		Routes:       &link.MemoryRoutes{},
		Engines:      map[string]link.Engine{},
		AdmitUnknown: true,
	}
	server.Engines["ocpp1.6"] = echoEngine{server: server}

	ctx := context.Background()

	// A station asks to connect through the gateway node "gateway-a".
	_ = server.Handle(ctx, &gateway.GatewayMessage{
		StationId:    "CS001",
		ConnectionId: "conn-1",
		Body: &gateway.GatewayMessage_Connect{Connect: &gateway.Connect{
			GatewayId:          "gateway-a",
			Subprotocols:       []string{"ocpp2.0.1", "ocpp1.6"},
			Tls:                false,
			ClientCertificates: nil,
			Authorization:      "",
		}},
	})

	// The station sends a frame on that connection.
	_ = server.Handle(ctx, &gateway.GatewayMessage{
		StationId:    "CS001",
		ConnectionId: "conn-1",
		Body: &gateway.GatewayMessage_Frame{Frame: &gateway.Frame{
			Data: []byte(`[2,"19223201","Heartbeat",{}]`),
		}},
	})

	// Output:
	// to gateway-a: accepted "ocpp1.6"
	// to gateway-a: send [2,"19223201","Heartbeat",{}]
}
