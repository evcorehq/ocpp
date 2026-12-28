//go:build !unit && !integration

package link_test

import (
	"context"
	"fmt"

	"github.com/evcorehq/ocpp-gateway/queue/memory"
	"github.com/evcorehq/ocpp/link"
	"github.com/evcorehq/ocppapi/gateway"
	"github.com/evcorehq/ocppcore/registry"
	"google.golang.org/protobuf/proto"
)

// echoEngine stands in for a version engine. It sends each frame back.
type echoEngine struct {
	server *link.Server
}

func (echoEngine) Allows(string) bool                    { return true }
func (echoEngine) Open(context.Context, link.Conn) error { return nil }
func (echoEngine) Closed(context.Context, link.Conn, link.Closure) error {
	return nil
}

func (e echoEngine) Frame(
	ctx context.Context,
	conn link.Conn,
	frame link.Frame,
) error {
	err := e.server.Send(ctx, conn, frame.Data)
	if err != nil {
		return fmt.Errorf("echo: %w", err)
	}

	return nil
}

// printAnswer prints a message of the core.
func printAnswer(answer *gateway.CoreMessage) {
	if result := answer.GetConnectResult(); result != nil {
		fmt.Println("accepted", result.GetAccepted().GetSubprotocol())
	} else {
		fmt.Println("send", string(answer.GetSend().GetData()))
	}
}

// answers is how many messages the core sends in ExampleServer.
const answers = 2

func ExampleServer() {
	broker := memory.NewBroker()
	server := &link.Server{
		// No slug: the default operator.
		Operator: "",
		Queue:    broker.Core(),
		Registry: &registry.Memory{},
		Routes:   &link.MemoryRoutes{},
		Engines:  map[string]link.Engine{},
		Now:      nil,
	}
	server.Engines["ocpp1.6"] = echoEngine{server: server}

	ctx := context.Background()

	// The registry holds the stations that may connect.
	err := server.Registry.Create(ctx, registry.New("CS001"))
	if err != nil {
		fmt.Println(err)
	}

	// A station asks to connect through the gateway node "gateway-a",
	// then sends a frame on that connection.
	offer := &gateway.Connect{ //nolint:exhaustruct_v5 // a deprecated field
		Subprotocols:       []string{"ocpp2.0.1", "ocpp1.6"},
		Tls:                false,
		ClientCertificates: nil,
		Authorization:      "",
	}
	connect := &gateway.GatewayMessage{
		OperatorSlug: "",
		Traceparent:  "",
		StationId:    "CS001",
		ConnectionId: "019b4000-0000-7000-8000-000000000001",
		GatewayId:    "gateway-a",
		Subprotocol:  "",
		Body:         &gateway.GatewayMessage_Connect{Connect: offer},
	}
	frame := &gateway.GatewayMessage{
		OperatorSlug: "",
		Traceparent:  "",
		StationId:    "CS001",
		ConnectionId: "019b4000-0000-7000-8000-000000000001",
		GatewayId:    "gateway-a",
		Subprotocol:  "ocpp1.6",
		Body: &gateway.GatewayMessage_Frame{Frame: &gateway.Frame{
			Data:       []byte(`[2,"19223201","Heartbeat",{}]`),
			ReceivedAt: nil,
		}},
	}

	for _, msg := range []*gateway.GatewayMessage{connect, frame} {
		err := server.Handle(ctx, msg)
		if err != nil {
			fmt.Println(err)
		}
	}

	// The gateway node reads the answers of the core.
	end, _ := broker.Gateway("gateway-a")

	for range answers {
		delivery, _ := end.Receive(ctx)

		var answer gateway.CoreMessage

		_ = proto.Unmarshal(delivery.Message().Body, &answer)
		_ = delivery.Ack(ctx)

		printAnswer(&answer)
	}

	// Output:
	// accepted ocpp1.6
	// send [2,"19223201","Heartbeat",{}]
}
