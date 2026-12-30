//go:build !unit && !integration

package main

import (
	"context"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"

	deciderpb "github.com/evcorehq/ocppapi/ocpp16/decider"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// askTimeout is the deadline of a call in these tests.
const askTimeout = 200 * time.Millisecond

// listen returns a listener on a free port of this host.
func listen(t *testing.T) net.Listener {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", loopback)
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}

	t.Cleanup(func() { _ = listener.Close() })

	return listener
}

// serveDecider serves a Decider that answers Unimplemented on listener.
func serveDecider(t *testing.T, listener net.Listener) {
	t.Helper()

	server := grpc.NewServer()
	deciderpb.RegisterDeciderServiceServer(
		server, deciderpb.UnimplementedDeciderServiceServer{},
	)

	go func() { _ = server.Serve(listener) }()

	t.Cleanup(server.Stop)
}

// askThrough returns a function that asks the Decider at address through one
// link, and returns the code of the answer.
func askThrough(t *testing.T, address string) func() codes.Code {
	t.Helper()

	link, err := newDeciderLink(address)
	if err != nil {
		t.Fatalf("newDeciderLink: %v", err)
	}

	t.Cleanup(func() { _ = link.Close() })

	client := deciderpb.NewDeciderServiceClient(link)

	return func() codes.Code {
		ctx, stop := context.WithTimeout(t.Context(), askTimeout)
		defer stop()

		_, err := client.Authorize(ctx, new(deciderpb.AuthorizeRequest))

		return status.Code(err)
	}
}

// proxy passes the connections of front on to address. The first one carries
// nothing more once dead is true, and nobody closes it.
type proxy struct {
	front   net.Listener
	address string
	dead    atomic.Bool
}

func (p *proxy) serve(ctx context.Context) {
	dead := &p.dead

	for {
		conn, err := p.front.Accept()
		if err != nil {
			return
		}

		target, err := new(net.Dialer).DialContext(ctx, "tcp", p.address)
		if err != nil {
			return
		}

		go pass(target, conn, dead)
		go pass(conn, target, dead)

		// The later connections stay alive.
		dead = new(atomic.Bool)
	}
}

// pass copies source to target until dead is true. It then drops the bytes.
func pass(target io.Writer, source io.Reader, dead *atomic.Bool) {
	const size = 4 << 10

	buffer := make([]byte, size)

	for {
		count, err := source.Read(buffer)
		if err != nil {
			return
		}

		if !dead.Load() {
			_, _ = target.Write(buffer[:count])
		}
	}
}

// The host of the Decider goes away without a word. After a few calls without
// an answer, the link opens a new connection.
func TestDeciderLink_deadConnection(t *testing.T) {
	t.Parallel()

	behind := listen(t)
	serveDecider(t, behind)

	between := new(proxy)
	between.front, between.address = listen(t), behind.Addr().String()

	go between.serve(t.Context())

	ask := askThrough(t, between.front.Addr().String())
	if got := ask(); got != codes.Unimplemented {
		t.Fatalf("before: %s", got)
	}

	between.dead.Store(true)

	for range maxSilent {
		if got := ask(); got != codes.DeadlineExceeded {
			t.Errorf("dead connection: %s, want %s",
				got, codes.DeadlineExceeded)
		}
	}

	if got := ask(); got != codes.Unimplemented {
		t.Errorf("new connection: %s, want the answer of the Decider", got)
	}
}

// The link asks a Decider that was away again soon after it is back.
func TestDeciderLink_reconnects(t *testing.T) {
	t.Parallel()

	if got := reconnect().MaxDelay; got != maxReconnect {
		t.Errorf("longest wait %v, want %v", got, maxReconnect)
	}
}
