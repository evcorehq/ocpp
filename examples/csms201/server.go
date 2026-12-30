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
	"github.com/evcorehq/ocpp201/decider"
	"github.com/evcorehq/ocpp201/memstore"
	"github.com/evcorehq/ocppcore"
	"github.com/evcorehq/ocppcore/engine"
	"github.com/evcorehq/ocppcore/registry"
	ocppjws "github.com/evcorehq/ocppws"
)

// errorKey is the log key of an error.
const errorKey = "error"

// central is a whole CSMS. It keeps its state in memory.
type central struct {
	logger *slog.Logger
	// stations holds each Charging Station that connected.
	stations *registry.Memory
	// rules is the OCPP engine.
	rules *engine.Engine
	// runner reads and writes the OCPP-J frames of each connection.
	runner *session.Runner
	// sockets holds the open *ocppjws.Conn of each connection ID.
	sockets sync.Map
}

// newHandler returns the HTTP handler of a CSMS. The business
// answers come from business. A Charging Station connects to
// ws://<host>/<identity>.
func newHandler(
	logger *slog.Logger, business decider.Decider,
) *ocppjws.Handler {
	stations := new(registry.Memory)
	//nolint:exhaustruct_v5 // It serves only the version that has a store.
	rules := engine.New(engine.Config{
		Stations: stations,
		Store201: memstore.New(), Decider201: business,
	})

	server := new(central)
	server.logger = logger
	server.stations = stations
	server.rules = rules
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
		Accept: server.accept, Serve: server.serve, PingInterval: time.Minute,
	}
}

// Send writes a frame to the Charging Station. It implements session.Sender.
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

// accept takes each Charging Station that speaks OCPP 2.0.1, and registers it:
// the engine knows the security profile of each station. It checks no
// password, so use it only for a test on a closed network. The security
// profiles are in github.com/evcorehq/ocppsecurity.
func (c *central) accept(
	ctx context.Context, handshake ocppjws.Handshake,
) (string, error) {
	err := c.stations.Create(ctx, registry.New(handshake.Identity))
	if err != nil && !errors.Is(err, registry.ErrStationExists) {
		return "", fmt.Errorf("register the station: %w", err)
	}

	return ocppjws.Negotiate(
		handshake.Subprotocols, []string{engine.OCPP201},
	), nil
}

// serve handles the frames of one connection until it closes.
func (c *central) serve(ctx context.Context, socket *ocppjws.Conn) {
	if !c.rules.Allows(engine.OCPP201, socket.Identity()) {
		c.logger.WarnContext(ctx, "OCPP 2.0.1 does not allow the identity",
			"station_id", socket.Identity())

		return
	}

	conn := session.Connection{
		StationID:    socket.Identity(),
		ConnectionID: rand.Text(),
		Subprotocol:  engine.OCPP201,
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
