package main

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/evcorehq/ocpp/apiserver"
	"github.com/evcorehq/ocpp/migrations"
	"github.com/evcorehq/ocppapi/gateway"
	"github.com/evcorehq/ocppqueue"
	"github.com/evcorehq/ocppqueue/memory"
	"github.com/evcorehq/testkit/testdb"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	tracenoop "go.opentelemetry.io/otel/trace/noop"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"
)

const (
	// nodeBoot is the boot id of the gateway nodes that the tests play.
	nodeBoot = "0190a5c8-0000-7000-8000-000000000000"
	// nodeWait bounds the wait for a message of the core.
	nodeWait = 30 * time.Second
	// envCertFile is the setting with the certificate of the APIs.
	envCertFile = "OCPP_API_TLS_CERT_FILE"
	// queueServer is the address of a queue that the tests replace.
	queueServer = "redis://queue:6379/0"
	// apiToken is the API token of the default operator.
	apiToken = "0123456789abcdef0123456789abcdef"
)

// TestMain starts PostgreSQL 16 for the integration tests and migrates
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

// wantCode checks the status code of a command.
func wantCode(t *testing.T, got <-chan codes.Code, want codes.Code) {
	t.Helper()

	if code := <-got; code != want {
		t.Errorf("code = %s, want %s", code, want)
	}
}

// env returns a lookup function over values, in place of os.LookupEnv.
func env(values map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		value, ok := values[key]

		return value, ok
	}
}

// noDecider is the dialFunc of a core without a CSMS.
func noDecider(string) (deciders, func() error, error) {
	return dialDecider(newSharedGate(), "")
}

// dialStation connects the station to the gateway on address, with security
// profile 1. The password is the bytes that the hexadecimal key stands for
// (OCPP 1.6 Security Whitepaper, A00.FR.205).
func dialStation(
	t *testing.T, address, station, key string,
) *websocket.Conn {
	t.Helper()

	password, err := hex.DecodeString(key)
	if err != nil {
		t.Fatalf("key: %v", err)
	}

	options := new(websocket.DialOptions)
	options.Subprotocols = []string{"ocpp1.6"}
	options.HTTPHeader = http.Header{"Authorization": {
		"Basic " + base64.StdEncoding.EncodeToString(
			append([]byte(station+":"), password...),
		),
	}}

	//nolint:bodyclose // No body after an upgrade.
	conn, _, err := websocket.Dial(
		t.Context(), "ws://"+address+"/"+station, options,
	)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}

	t.Cleanup(func() { _ = conn.CloseNow() })

	return conn
}

// wantBoot sends a BootNotification and checks the answer of a core
// without a Decider.
func wantBoot(t *testing.T, conn *websocket.Conn) {
	t.Helper()

	err := conn.Write(t.Context(), websocket.MessageText, []byte(
		`[2,"boot-1","BootNotification",{`+
			`"chargePointVendor":"VendorX","chargePointModel":"SingleSocket"}]`,
	))
	if err != nil {
		t.Fatalf("Write: %v", err)
	}

	_, answer, err := conn.Read(t.Context())
	if err != nil {
		t.Fatalf("Read: %v", err)
	}

	if !strings.HasPrefix(string(answer), `[3,"boot-1",`) ||
		!strings.Contains(string(answer), `"status":"Pending"`) {
		t.Errorf("answer = %s, want a BootNotification.conf", answer)
	}
}
