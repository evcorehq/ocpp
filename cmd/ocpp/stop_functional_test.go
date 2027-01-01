//go:build !unit && !integration

package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/evcorehq/ocpp/settings"
	adminpb "github.com/evcorehq/ocppapi/admin"
	commandpb "github.com/evcorehq/ocppapi/command"
	datapb "github.com/evcorehq/ocppapi/data"
	"github.com/evcorehq/ocppqueue"
	"github.com/evcorehq/ocppqueue/memory"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

var errServer = errors.New("broken server")

// program is a core that runs with its API server.
type program struct {
	fixture

	core *core
	// stop sends the signal to stop, and ended gives the error of the core.
	stop  func()
	ended <-chan error
}

// startProgram runs a core with its stores in memory.
func startProgram(t *testing.T) program {
	t.Helper()

	return startProgramOn(t, memory.NewBroker(), gatewaysElsewhere)
}

// startProgramOn is startProgram with the given queue and stations.
func startProgramOn(
	t *testing.T, broker *memory.Broker, stations serveStations,
) program {
	t.Helper()

	composed := newMemoryCore(broker.Open())

	err := composed.setDefault(t.Context(), apiToken, "")
	if err != nil {
		t.Fatalf("setDefault: %v", err)
	}

	ready := make(chan string, oneResult)
	ended := make(chan error, oneResult)
	ctx, stop := context.WithCancel(t.Context())
	config := new(settings.Core)
	config.APIListenAddress = loopback

	go func() {
		ended <- serve(ctx, composed, stations, *config,
			listening("api_listen_address", ready))
	}()

	address := <-ready

	conn, err := grpc.NewClient(
		address,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithUnaryInterceptor(withToken),
	)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	return program{
		fixture: fixture{
			gateway: testNode{queue: broker.Open(), id: gatewayID},
			command: commandpb.NewCommandServiceClient(conn),
			admin:   adminpb.NewAdministrationServiceClient(conn),
			data:    datapb.NewDataServiceClient(conn),
			address: address,
			conn:    conn,
			offered: []string{ocpp16},
			version: ocpp16,
		},
		core: composed, stop: stop, ended: ended,
	}
}

// listening returns a logger that gives ready the address in the attribute key.
func listening(key string, ready chan<- string) *slog.Logger {
	return slog.New(slog.NewJSONHandler(discardWriter{}, &slog.HandlerOptions{
		AddSource: false, Level: nil,
		ReplaceAttr: func(_ []string, attr slog.Attr) slog.Attr {
			if attr.Key == key {
				ready <- attr.Value.String()
			}

			return attr
		},
	}))
}

// discardWriter drops the log lines. Unlike [io.Discard], it makes slog format
// them first.
type discardWriter struct{}

func (discardWriter) Write(line []byte) (int, error) { return len(line), nil }

// withToken is a client interceptor that sends the API token.
func withToken(
	ctx context.Context,
	method string,
	request, reply any,
	conn *grpc.ClientConn,
	invoke grpc.UnaryInvoker,
	options ...grpc.CallOption,
) error {
	return invoke(metadata.AppendToOutgoingContext(
		ctx, "authorization", "Bearer "+apiToken,
	), method, request, reply, conn, options...)
}

// reset sends a Reset, and returns the channel with its status code.
func (p program) reset(t *testing.T) <-chan codes.Code {
	t.Helper()

	code := make(chan codes.Code, oneResult)

	go func() {
		_, err := p.command.Reset(t.Context(), &commandpb.ResetRequest{
			StationId:  stationID,
			Type:       commandpb.ResetEnumType_RESET_ENUM_TYPE_HARD,
			CustomData: nil, EvseId: nil,
		})
		code <- status.Code(err)
	}()

	return code
}

// wantStopped checks that the core ends without an error, and that it says
// that it does not serve.
func (p program) wantStopped(t *testing.T) {
	t.Helper()

	err := <-p.ended
	if err != nil {
		t.Errorf("serve: %v", err)
	}

	if !p.isStopped(t) {
		t.Error("the health is SERVING, want NOT_SERVING")
	}
}

// isStopped reports whether the core says that it does not serve.
func (p program) isStopped(t *testing.T) bool {
	t.Helper()

	answer, err := p.core.health.Check(
		t.Context(), new(healthpb.HealthCheckRequest),
	)
	if err != nil {
		t.Fatalf("health: %v", err)
	}

	return answer.GetStatus() == healthpb.HealthCheckResponse_NOT_SERVING
}

// A core that stops still gets the answer to a command that the station runs.
func TestServe_StopAnswersCommand(t *testing.T) {
	t.Parallel()

	core := startProgram(t)
	core.connect(t)
	code := core.reset(t)
	frame := core.sent(t)

	core.stop()

	for !core.isStopped(t) {
		time.Sleep(time.Millisecond)
	}

	core.frame(t, answerTo(t, frame))
	wantCode(t, code, codes.OK)
	core.wantStopped(t)
}

// A station that does not answer in time may have run the command. The core
// must not say that nothing was sent.
func TestServe_StopEndsSilentCommand(t *testing.T) {
	t.Parallel()

	core := startProgram(t)
	core.connect(t)
	code := core.reset(t)
	core.sent(t)
	core.stop()
	wantCode(t, code, codes.DeadlineExceeded)
	core.wantStopped(t)
}

// brokenListener is an API listener that fails for good.
type brokenListener struct {
	net.Listener
}

func (brokenListener) Accept() (net.Conn, error) { return nil, errServer }

// A core without its APIs ends, so that its supervisor starts it again.
func TestServe_ListenerFails(t *testing.T) {
	t.Parallel()

	listener, err := new(net.ListenConfig).Listen(
		t.Context(), "tcp", loopback,
	)
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}

	err = serveOn(t.Context(), newMemoryCore(memory.NewBroker().Open()),
		gatewaysElsewhere,
		brokenListener{Listener: listener}, quiet())
	if !errors.Is(err, errServer) {
		t.Errorf("serveOn: %v, want errServer", err)
	}
}

// awayQueue is a queue whose server is away for the first faults of Receive.
type awayQueue struct {
	ocppqueue.Queue

	faults *atomic.Int32
}

//nolint:ireturn // the interface of the queue asks for it.
func (q awayQueue) Receive(
	ctx context.Context, destination string,
) (ocppqueue.Delivery, error) {
	if q.faults.Add(-oneResult) >= noMessage {
		return nil, errServer
	}

	//nolint:wrapcheck // a pass-through
	return q.Queue.Receive(ctx, destination)
}

// The core waits for a queue server that is away, and then goes on.
func TestCore_QueueAway(t *testing.T) {
	t.Parallel()

	broker := memory.NewBroker()
	away := awayQueue{Queue: broker.Open(), faults: new(atomic.Int32)}
	// Every receiver can take one fault, so no message comes before a retry.
	away.faults.Store(receivers + repliers)

	composed := newMemoryCore(away)
	ctx, stop := context.WithCancel(t.Context())
	ended := make(chan error, oneResult)

	go func() { ended <- composed.serve(ctx) }()

	fix := new(fixture)
	fix.gateway = testNode{queue: broker.Open(), id: gatewayID}
	fix.offered = []string{ocpp16}

	// The registry has no station, so the answer is a refusal.
	if got := fix.dial(t, ""); got.GetRefused() == nil {
		t.Errorf("ConnectResult = %v, want a refusal", got)
	}

	if left := away.faults.Load(); left >= noMessage {
		t.Errorf("%d faults left, want none", left)
	}

	stop()

	err := <-ended
	if err != nil {
		t.Errorf("serve: %v", err)
	}
}

// Nobody opens a closed queue again, so the core ends.
func TestCore_QueueClosed(t *testing.T) {
	t.Parallel()

	queue := memory.NewBroker().Open()

	err := queue.Close()
	if err != nil {
		t.Fatalf("Close: %v", err)
	}

	err = newMemoryCore(queue).serve(t.Context())
	if !errors.Is(err, ocppqueue.ErrClosed) {
		t.Errorf("serve: %v, want ErrClosed", err)
	}
}
