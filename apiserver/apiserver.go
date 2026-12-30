package apiserver

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net"
	"net/http"
	"time"

	"github.com/evcorehq/ocpp/internal/rpctelemetry"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
)

const (
	// http2Start is how each HTTP/2 connection starts (RFC 9113, section
	// 3.4). No HTTP/1.1 request starts with it.
	http2Start = "PRI"
	// headerTimeout bounds the first bytes of a connection and the header
	// of an HTTP request.
	headerTimeout = 10 * time.Second
	// idleTimeout is how long an HTTP connection stays open without a request.
	idleTimeout = 2 * time.Minute
	// pingInterval is how often a gRPC client may send a keepalive ping. The
	// default of gRPC, 5 minutes, is longer than a load balancer keeps a quiet
	// event stream.
	pingInterval = 5 * time.Second
	// acceptPause is the wait after an Accept that failed for a moment, for
	// example because the process has too many open files.
	acceptPause = 100 * time.Millisecond
	// servers is how many servers a Server runs: gRPC and HTTP.
	servers = 2
)

// Server serves gRPC services in three forms. Use [New].
type Server struct {
	grpc *grpc.Server
	web  *http.Server
	// local is the connection of REST and MCP to grpc.
	local *grpc.ClientConn
	// grpcConns and webConns take the connections by their protocol.
	grpcConns *listener
	webConns  *listener
	logger    *slog.Logger
}

// New returns a Server for services. Each request must send a token, as
// "Authorization: Bearer <token>". It gets the implementation of the service
// that access gives for the token, or the status PermissionDenied when access
// gives none. So services names every service of the server. Only the gRPC
// health service needs no token, and always has the implementation of
// services.
//
// The logger takes the faults that no client sees. The telemetry records each
// request, and goes on with the trace of a client that sends a traceparent and
// a good token. Call [Server.Shutdown] in the end, also when Serve was never
// called.
func New(
	ctx context.Context,
	services *Services,
	access Access,
	logger *slog.Logger,
	telemetry Telemetry,
) (*Server, error) {
	callers := authenticator{access: access, logger: logger}
	telemetry = telemetry.orNone()
	calls := rpctelemetry.New(
		telemetry.Tracers, telemetry.Meters, telemetry.Payloads,
	)
	faults := faultLog{logger: logger}
	server := grpc.NewServer(
		grpc.KeepaliveEnforcementPolicy(keepalive.EnforcementPolicy{
			MinTime: pingInterval, PermitWithoutStream: true,
		}),
		grpc.ChainUnaryInterceptor(
			calls.UnaryServer(known), checkUnary, faults.unary,
		),
		grpc.ChainStreamInterceptor(
			callers.identifyStream, calls.StreamServer(known), checkStream,
			faults.stream,
		),
	)
	//nolint:contextcheck // a stream has its own context.
	offer(server, services, callers)

	grpcConns := newListener()

	local, err := grpc.NewClient(
		"passthrough:///in-process",
		grpc.WithContextDialer(grpcConns.dial),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		// The answer is in this process already, whatever its size.
		grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(math.MaxInt32)),
	)
	if err != nil {
		return nil, fmt.Errorf("apiserver: local connection: %w", err)
	}

	handler, err := newHandler(ctx, local, logger)
	if err != nil {
		return nil, errors.Join(err, local.Close())
	}

	web := new(http.Server)
	web.Handler = callers.handler(
		newWebRecorder(telemetry).handler(checkWeb(handler)),
	)
	web.ReadHeaderTimeout = headerTimeout
	web.IdleTimeout = idleTimeout
	web.ErrorLog = slog.NewLogLogger(logger.Handler(), slog.LevelWarn)

	return &Server{
		grpc:      server,
		web:       web,
		local:     local,
		grpcConns: grpcConns,
		webConns:  newListener(),
		logger:    logger,
	}, nil
}

// Serve serves the connections of source until Shutdown, and then returns
// nil. It returns early, with an error, when source fails. The caller closes
// source before Shutdown. Serve takes no new connection once ctx ends.
func (s *Server) Serve(ctx context.Context, source net.Listener) error {
	served := make(chan error, servers)

	go func() { served <- s.grpc.Serve(s.grpcConns) }()
	go func() { served <- s.web.Serve(s.webConns) }()

	err := s.accept(ctx, source)
	if err != nil {
		return err
	}

	// The servers end with Shutdown. The first one tells it by an error
	// that says only that.
	for range servers {
		err = errors.Join(err, faultOf(<-served))
	}

	return err
}

// faultOf returns err, or nil when err only says that the server stopped.
func faultOf(err error) error {
	if errors.Is(err, http.ErrServerClosed) ||
		errors.Is(err, grpc.ErrServerStopped) {
		return nil
	}

	return err
}

// Shutdown lets the open requests end, or cuts them when ctx ends.
func (s *Server) Shutdown(ctx context.Context) {
	if s.web.Shutdown(ctx) != nil {
		_ = s.web.Close()
	}

	_ = s.webConns.Close()
	_ = s.local.Close()

	stopped := make(chan struct{})

	go func() {
		s.grpc.GracefulStop()
		close(stopped)
	}()

	select {
	case <-stopped:
	case <-ctx.Done():
		s.grpc.Stop()
	}

	_ = s.grpcConns.Close()
}

// accept hands each connection of source to its server, until source is
// closed.
func (s *Server) accept(ctx context.Context, source net.Listener) error {
	for {
		conn, err := source.Accept()

		switch {
		case err == nil:
			go s.route(ctx, conn)
		case errors.Is(err, net.ErrClosed):
			return nil
		case isTemporary(err):
			s.logger.WarnContext(ctx, "accept", slog.Any("error", err))
			time.Sleep(acceptPause)
		default:
			return fmt.Errorf("apiserver: accept: %w", err)
		}
	}
}

// isTemporary reports whether a later Accept may work, as net/http does.
func isTemporary(err error) bool {
	var fault interface{ Temporary() bool }

	return errors.As(err, &fault) && fault.Temporary()
}

// route reads the first bytes of conn and hands it to the gRPC server or to
// the HTTP server.
func (s *Server) route(ctx context.Context, conn net.Conn) {
	start := make([]byte, len(http2Start))

	_ = conn.SetReadDeadline(time.Now().Add(headerTimeout))

	_, err := io.ReadFull(conn, start)
	if err != nil {
		_ = conn.Close()

		return
	}

	_ = conn.SetReadDeadline(time.Time{})

	target := s.webConns
	if string(start) == http2Start {
		target = s.grpcConns
	}

	_ = target.deliver(ctx, &startedConn{
		Conn: conn, reader: io.MultiReader(bytes.NewReader(start), conn),
	})
}

// startedConn is a connection whose first bytes were read already. Read gives
// them again.
type startedConn struct {
	net.Conn

	reader io.Reader
}

// Read implements [net.Conn].
func (c *startedConn) Read(buffer []byte) (int, error) {
	//nolint:wrapcheck // the server needs io.EOF as it is.
	return c.reader.Read(buffer)
}
