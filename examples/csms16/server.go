package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/evcorehq/ocpp/session"
	"github.com/evcorehq/ocpp16/decider"
	"github.com/evcorehq/ocpp16/memstore"
	"github.com/evcorehq/ocppcore"
	"github.com/evcorehq/ocppcore/engine"
	"github.com/evcorehq/ocppcore/registry"
	ocppjws "github.com/evcorehq/ocppj-ws"
)

// errorKey is the log key of an error.
const errorKey = "error"

// central is a whole Central System. It keeps its state in memory.
type central struct {
	logger *slog.Logger
	// runner reads and writes the OCPP-J frames of each connection.
	runner *session.Runner
	// sockets holds the open *ocppjws.Conn of each connection ID.
	sockets sync.Map
}

// newHandler returns the HTTP handler of a Central System. The business
// answers come from business. A Charge Point connects to
// ws://<host>/<identity>.
func newHandler(
	logger *slog.Logger, business decider.Decider,
) *ocppjws.Handler {
	//nolint:exhaustruct_v5 // It serves only the version that has a store.
	rules := engine.New(engine.Config{
		Stations: new(registry.Memory),
		Store16:  memstore.New(), Decider16: business,
	})

	server := new(central)
	server.logger = logger
	server.runner = session.New(session.Config{
		Engine:   func() *engine.Engine { return rules },
		Store:    new(ocppcore.MemoryStore),
		Sender:   server,
		Receive:  nil,
		Exchange: nil,
		Timeout:  ocppcore.ResponseTimeout,
		Now:      time.Now,
	})

	//nolint:exhaustruct_v5 // The ReadLimit keeps its default.
	return &ocppjws.Handler{
		Accept: accept, Serve: server.serve, PingInterval: time.Minute,
	}
}

// Send writes a frame to the Charge Point. It implements session.Sender.
func (c *central) Send(
	ctx context.Context, conn session.Connection, frame []byte,
) error {
	value, _ := c.sockets.Load(conn.ConnectionID)

	socket, open := value.(*ocppjws.Conn)
	if !open {
		return session.ErrOffline
	}

	err := socket.Write(ctx, frame)
	if err != nil {
		return fmt.Errorf("write the frame: %w", err)
	}

	return nil
}

// accept takes each Charge Point that speaks OCPP 1.6. It checks no
// password, so use it only for a test on a closed network. The security
// profiles are in github.com/evcorehq/ocppsecurity.
func accept(
	_ context.Context, handshake ocppjws.Handshake,
) (string, error) {
	return ocppjws.Negotiate(
		handshake.Subprotocols, []string{engine.OCPP16},
	), nil
}

// serve handles the frames of one connection until it closes.
func (c *central) serve(ctx context.Context, socket *ocppjws.Conn) {
	conn := session.Connection{
		StationID:    socket.Identity(),
		ConnectionID: rand.Text(),
		Subprotocol:  engine.OCPP16,
	}
	logger := c.logger.With("station_id", socket.Identity())

	c.sockets.Store(conn.ConnectionID, socket)
	defer c.sockets.Delete(conn.ConnectionID)

	err := c.runner.Open(ctx, conn)
	if err != nil {
		logger.ErrorContext(ctx, "open", errorKey, err)

		return
	}

	defer func() {
		// ctx has ended when the connection is gone.
		closeErr := c.runner.Closed(context.WithoutCancel(ctx), conn)
		if closeErr != nil {
			logger.ErrorContext(ctx, "close", errorKey, closeErr)
		}
	}()

	err = c.readFrames(ctx, conn, socket)
	logger.InfoContext(ctx, "disconnected", "reason", err)
}

// readFrames gives each frame of the connection to the runner, and returns why
// it stopped.
func (c *central) readFrames(
	ctx context.Context, conn session.Connection, socket *ocppjws.Conn,
) error {
	for {
		frame, err := socket.Read(ctx)
		if err != nil {
			return fmt.Errorf("read a frame: %w", err)
		}

		err = c.runner.Frame(ctx, conn, frame, time.Now())
		// A frame that was handled with a fault, such as a malformed one,
		// leaves the connection open. After another fault it closes, and the
		// station connects again.
		if err != nil && !errors.Is(err, session.ErrHandled) {
			return fmt.Errorf("handle a frame: %w", err)
		}
	}
}

var (
	_ session.Sender = (*central)(nil)
	_ http.Handler   = (*ocppjws.Handler)(nil)
)
