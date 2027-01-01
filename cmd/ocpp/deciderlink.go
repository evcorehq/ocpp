package main

import (
	"context"
	"fmt"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

const (
	// connectTimeout is the least time that a connection to the Decider gets
	// to open.
	connectTimeout = 5 * time.Second
	// maxReconnect is the longest wait between two attempts to connect to a
	// Decider that is away. The default of gRPC, 2 minutes, would keep the
	// drivers waiting long after the Decider is back.
	maxReconnect = 2 * time.Second
	// maxSilent is how many calls in a row may end without any answer before
	// the link opens a new connection.
	maxSilent = 3
	// noSilent is silent after an answer.
	noSilent = 0
)

// deciderLink is the connection to the Decider of one operator. It opens a new
// connection when the old one carries nothing more, for example because a host
// or a proxy went away without a word. gRPC would keep that one until TCP gives
// up, after many minutes. A keepalive is no way out: a gRPC server refuses
// pings more often than each 5 minutes by default.
type deciderLink struct {
	gate *deciderGate
	conn *grpc.ClientConn
	open func() (*grpc.ClientConn, error)
	// silent counts the calls on conn in a row that ended without an answer.
	silent int
	// closed says that the link ended. It then opens no new connection.
	closed bool
	mu     sync.Mutex
}

var _ grpc.ClientConnInterface = (*deciderLink)(nil)

// newDeciderLink returns the link to the Decider at address. All links share
// one gate. Every connection has the options.
func newDeciderLink(
	shared *deciderGate,
	address string,
	options ...grpc.DialOption,
) (*deciderLink, error) {
	link := new(deciderLink)
	link.gate = newDeciderGate(shared)

	options = append(options,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithConnectParams(grpc.ConnectParams{
			Backoff:           reconnect(),
			MinConnectTimeout: connectTimeout,
		}),
	)
	link.open = func() (*grpc.ClientConn, error) {
		return grpc.NewClient(address, options...)
	}

	conn, err := link.open()
	if err != nil {
		return nil, fmt.Errorf("decider: %w", err)
	}

	link.conn = conn

	return link, nil
}

func reconnect() backoff.Config {
	pauses := backoff.DefaultConfig
	pauses.MaxDelay = maxReconnect

	return pauses
}

// Invoke implements [grpc.ClientConnInterface]. A call that waited at the gate
// uses the connection of the moment that it gets a place.
func (l *deciderLink) Invoke(
	ctx context.Context,
	method string,
	request, reply any,
	options ...grpc.CallOption,
) error {
	return l.gate.call(ctx, func() error {
		conn := l.current()
		err := conn.Invoke(ctx, method, request, reply, options...)
		l.note(conn, status.Code(err))

		return err //nolint:wrapcheck // the client reads the status.
	})
}

// NewStream implements [grpc.ClientConnInterface]. The Decider has no streams.
//
//nolint:ireturn // the interface wants it.
func (l *deciderLink) NewStream(
	ctx context.Context,
	description *grpc.StreamDesc,
	method string,
	options ...grpc.CallOption,
) (grpc.ClientStream, error) {
	//nolint:wrapcheck // the client reads the status.
	return l.current().NewStream(ctx, description, method, options...)
}

// Close closes the connection. A call that still runs opens no new one.
func (l *deciderLink) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.closed = true

	return l.conn.Close() //nolint:wrapcheck // the end of the link
}

func (l *deciderLink) current() *grpc.ClientConn {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.conn
}

// note counts the calls on conn without an answer, and opens a new connection
// after maxSilent of them. The calls that still run on the old one can end
// first.
func (l *deciderLink) note(conn *grpc.ClientConn, code codes.Code) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.closed || conn != l.conn || code == codes.Canceled {
		return
	}

	if code != codes.DeadlineExceeded {
		l.silent = noSilent

		return
	}

	l.silent++
	if l.silent < maxSilent {
		return
	}

	l.silent = noSilent

	next, err := l.open()
	if err != nil {
		return // Unreachable: the same address and options worked before.
	}

	l.conn = next

	time.AfterFunc(closeDeciderAfter, func() { _ = conn.Close() })
}
