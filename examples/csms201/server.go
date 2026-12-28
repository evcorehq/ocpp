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

	"github.com/evcorehq/ocpp/session201"
	"github.com/evcorehq/ocpp201/decider"
	"github.com/evcorehq/ocpp201/dispatch"
	"github.com/evcorehq/ocpp201/memstore"
	"github.com/evcorehq/ocpp201j"
	"github.com/evcorehq/ocppcore"
	ocppjws "github.com/evcorehq/ocppj-ws"
)

// errorKey is the log key of an error.
const errorKey = "error"

// central is a whole CSMS. It keeps its state in memory.
type central struct {
	logger *slog.Logger
	// runner reads and writes the OCPP-J frames of each connection.
	runner *session201.Runner
	// sockets holds the open *ocppjws.Conn of each ConnectionId.
	sockets sync.Map
}

// newHandler returns the HTTP handler of a CSMS. The business
// answers come from business. A Charging Station connects to
// ws://<host>/<identity>.
func newHandler(
	logger *slog.Logger, business decider.Decider,
) *ocppjws.Handler {
	dispatcher := dispatch.New(dispatch.Config{
		Store: memstore.New(), Decider: business, Now: time.Now,
	})

	server := new(central)
	server.logger = logger
	server.runner = session201.New(session201.Config{
		Store:  new(ocppcore.MemoryStore),
		Sender: server,
		Handle: func(
			ctx context.Context,
			identity ocpp201j.ChargingStationIdentity,
			call ocpp201j.Call,
			_ time.Time,
		) (ocpp201j.Message, error) {
			return dispatcher.HandleCall(ctx, identity, call)
		},
		Sending:  nil,
		Answered: nil,
		Lock:     nil,
		Timeout:  ocppcore.ResponseTimeout,
		Now:      time.Now,
	})

	//nolint:exhaustruct_v5 // The ReadLimit keeps its default.
	return &ocppjws.Handler{
		Accept: accept, Serve: server.serve, PingInterval: time.Minute,
	}
}

// Send writes a frame to the Charging Station. It implements session201.Sender.
func (c *central) Send(
	ctx context.Context, conn session201.Connection, frame []byte,
) error {
	value, _ := c.sockets.Load(conn.ConnectionId)

	socket, open := value.(*ocppjws.Conn)
	if !open {
		return session201.ErrOffline
	}

	err := socket.Write(ctx, frame)
	if err != nil {
		return fmt.Errorf("write the frame: %w", err)
	}

	return nil
}

// accept takes each Charging Station that speaks OCPP 2.0.1. It checks no
// password, so use it only for a test on a closed network. The security
// profiles are in github.com/evcorehq/ocppsecurity.
func accept(
	_ context.Context, handshake ocppjws.Handshake,
) (string, error) {
	return ocppjws.Negotiate(
		handshake.Subprotocols, []string{session201.Subprotocol},
	), nil
}

// serve handles the frames of one connection until it closes.
func (c *central) serve(ctx context.Context, socket *ocppjws.Conn) {
	identity, err := ocpp201j.NewChargingStationIdentity(socket.Identity())
	if err != nil {
		c.logger.WarnContext(ctx, "identity", errorKey, err)

		return
	}

	conn := session201.Connection{
		Identity:     identity,
		ConnectionId: rand.Text(),
	}
	logger := c.logger.With("station_id", socket.Identity())

	c.sockets.Store(conn.ConnectionId, socket)
	defer c.sockets.Delete(conn.ConnectionId)

	err = c.runner.Open(ctx, conn)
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
	ctx context.Context, conn session201.Connection, socket *ocppjws.Conn,
) error {
	for {
		frame, err := socket.Read(ctx)
		if err != nil {
			return fmt.Errorf("read a frame: %w", err)
		}

		err = c.runner.Frame(ctx, conn, frame, time.Now())
		// After a malformed frame the connection goes on. After a fault of
		// the server it closes, and the station connects again.
		if err != nil && !errors.Is(err, session201.ErrMalformed) {
			return fmt.Errorf("handle a frame: %w", err)
		}
	}
}

var (
	_ session201.Sender = (*central)(nil)
	_ http.Handler      = (*ocppjws.Handler)(nil)
)
