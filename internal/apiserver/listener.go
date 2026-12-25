package apiserver

import (
	"context"
	"net"
	"sync"
)

// listener is a [net.Listener] whose connections come from deliver and
// dial, not from a socket.
type listener struct {
	conns  chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func newListener() *listener {
	return &listener{
		conns:  make(chan net.Conn),
		closed: make(chan struct{}),
		once:   sync.Once{},
	}
}

// Accept returns the next connection, or [net.ErrClosed] after Close.
func (l *listener) Accept() (net.Conn, error) {
	select {
	case conn := <-l.conns:
		return conn, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

// Close ends Accept, deliver and dial.
func (l *listener) Close() error {
	l.once.Do(func() { close(l.closed) })

	return nil
}

// Addr returns a name, because the listener has no address.
func (*listener) Addr() net.Addr {
	return &net.UnixAddr{Name: "in-process", Net: "pipe"}
}

// deliver hands conn to Accept. It closes conn when the listener is closed.
func (l *listener) deliver(ctx context.Context, conn net.Conn) error {
	select {
	case l.conns <- conn:
		return nil
	case <-l.closed:
		_ = conn.Close()

		return net.ErrClosed
	case <-ctx.Done():
		_ = conn.Close()

		return ctx.Err() //nolint:wrapcheck // the caller knows its context.
	}
}

// dial opens a connection inside the process and returns the client end.
func (l *listener) dial(ctx context.Context, _ string) (net.Conn, error) {
	client, server := net.Pipe()

	err := l.deliver(ctx, server)
	if err != nil {
		return nil, err
	}

	return client, nil
}
