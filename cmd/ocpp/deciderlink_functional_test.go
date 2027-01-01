//go:build !unit && !integration

package main

import (
	"context"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	deciderpb "github.com/evcorehq/ocppapi/ocpp16/decider"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/status"
)

const (
	// askTimeout is the deadline of a call that gets no answer.
	askTimeout = 200 * time.Millisecond
	// enough is the deadline of a call that gets one.
	enough = 10 * time.Second
)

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

// linkTo returns a link to the Decider at address.
func linkTo(t *testing.T, address string) *deciderLink {
	t.Helper()

	link, err := newDeciderLink(newSharedGate(), address)
	if err != nil {
		t.Fatalf("newDeciderLink: %v", err)
	}

	t.Cleanup(func() { _ = link.Close() })

	return link
}

// askOn asks the Decider through link, and returns the code of the answer.
func askOn(
	t *testing.T, link *deciderLink, timeout time.Duration,
) codes.Code {
	t.Helper()

	ctx, stop := context.WithTimeout(t.Context(), timeout)
	defer stop()

	_, err := deciderpb.NewDeciderServiceClient(link).Authorize(
		ctx, new(deciderpb.AuthorizeRequest),
	)

	return status.Code(err)
}

// deadLink returns a link whose connection carried one answer and is dead now.
// The next connection works.
func deadLink(t *testing.T) *deciderLink {
	t.Helper()

	behind := listen(t)
	serveDecider(t, behind)

	between := new(proxy)
	between.front, between.address = listen(t), behind.Addr().String()

	go between.serve(t.Context())

	link := linkTo(t, between.front.Addr().String())
	if got := askOn(t, link, enough); got != codes.Unimplemented {
		t.Fatalf("before: %s", got)
	}

	between.dead.Store(true)

	return link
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

	link := deadLink(t)

	for range maxSilent {
		if got := askOn(t, link, askTimeout); got != codes.DeadlineExceeded {
			t.Errorf("dead connection: %s, want %s",
				got, codes.DeadlineExceeded)
		}
	}

	if got := askOn(t, link, enough); got != codes.Unimplemented {
		t.Errorf("new connection: %s, want the answer of the Decider", got)
	}
}

// waitingContext tells waits when a call starts to wait for its end, which the
// gate does only for a call without a place.
type waitingContext struct {
	context.Context //nolint:containedctx // it changes one method

	waits chan struct{}
}

func (c waitingContext) Done() <-chan struct{} {
	select {
	case c.waits <- struct{}{}:
	default:
	}

	return c.Context.Done()
}

// A call that waits for a place while the connection is dead goes out on the
// new one.
func TestDeciderLink_waitingCall(t *testing.T) {
	t.Parallel()

	link := deadLink(t)

	for range maxDeciderCalls {
		link.gate.places <- struct{}{}
	}

	limited, stop := context.WithTimeout(t.Context(), enough)
	defer stop()

	ctx := waitingContext{
		Context: limited, waits: make(chan struct{}, maxSilent),
	}
	answer := make(chan codes.Code)

	go func() {
		_, err := deciderpb.NewDeciderServiceClient(link).Authorize(
			ctx, new(deciderpb.AuthorizeRequest),
		)
		answer <- status.Code(err)
	}()

	<-ctx.waits

	old := link.current()
	for range maxSilent {
		link.note(old, codes.DeadlineExceeded)
	}

	link.gate.leave()
	wantCode(t, answer, codes.Unimplemented)
}

// The link asks a Decider that was away again soon after it is back.
func TestDeciderLink_reconnects(t *testing.T) {
	t.Parallel()

	// docs/adr/0017
	const longest = 2 * time.Second

	if got := reconnect().MaxDelay; got != longest {
		t.Errorf("longest wait %v, want %v", got, longest)
	}
}

// The calls that end after Close must not open a connection that nobody closes.
func TestDeciderLink_closed(t *testing.T) {
	t.Parallel()

	link := linkTo(t, "127.0.0.1:1")
	last := link.current()

	err := link.Close()
	if err != nil {
		t.Fatalf("Close: %v", err)
	}

	for range maxSilent {
		link.note(last, codes.DeadlineExceeded)
	}

	if link.current() != last {
		t.Error("a closed link opened a new connection")
	}
}

// Close and the last calls can end at the same moment. In any order, no
// connection stays open.
func TestDeciderLink_closedWhileCallsEnd(t *testing.T) {
	t.Parallel()

	link := linkTo(t, "127.0.0.1:1")
	last := link.current()

	var group sync.WaitGroup

	for range maxSilent {
		group.Go(func() { link.note(last, codes.DeadlineExceeded) })
	}

	group.Go(func() { _ = link.Close() })
	group.Wait()

	if got := link.current().GetState(); got != connectivity.Shutdown {
		t.Errorf("the connection is %s, want it closed", got)
	}
}
