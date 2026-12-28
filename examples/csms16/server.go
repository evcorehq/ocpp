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

	"github.com/evcorehq/ocpp/session16"
	"github.com/evcorehq/ocpp16/chargepoint"
	"github.com/evcorehq/ocpp16/decider"
	"github.com/evcorehq/ocpp16/dispatch"
	"github.com/evcorehq/ocpp16/memstore"
	"github.com/evcorehq/ocpp16j"
	"github.com/evcorehq/ocppcore"
	ocppjws "github.com/evcorehq/ocppj-ws"
)

// errorKey is the log key of an error.
const errorKey = "error"

// central is a whole Central System. It keeps its state in memory.
type central struct {
	logger *slog.Logger
	// runner reads and writes the OCPP-J frames of each connection.
	runner *session16.Runner
	// sockets holds the open *ocppjws.Conn of each ConnectionId.
	sockets sync.Map
}

// newHandler returns the HTTP handler of a Central System. The business
// answers come from business. A Charge Point connects to
// ws://<host>/<identity>.
func newHandler(
	logger *slog.Logger, business decider.Decider,
) *ocppjws.Handler {
	dispatcher := dispatch.New(dispatch.Config{
		Store: memstore.New(), Decider: business, Now: time.Now,
	})

	server := new(central)
	server.logger = logger
	server.runner = session16.New(session16.Config{
		Store:  new(ocppcore.MemoryStore),
		Sender: server,
		Handle: func(
			ctx context.Context,
			identity chargepoint.Identity,
			call ocpp16j.Call,
			_ time.Time,
		) (ocpp16j.Message, error) {
			return dispatcher.HandleCall(ctx, identity, call)
		},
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

// Send writes a frame to the Charge Point. It implements session16.Sender.
func (c *central) Send(
	ctx context.Context, conn session16.Connection, frame []byte,
) error {
	value, _ := c.sockets.Load(conn.ConnectionId)

	socket, open := value.(*ocppjws.Conn)
	if !open {
		return session16.ErrOffline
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
		handshake.Subprotocols, []string{session16.Subprotocol},
	), nil
}

// serve handles the frames of one connection until it closes.
func (c *central) serve(ctx context.Context, socket *ocppjws.Conn) {
	conn := session16.Connection{
		Identity:     socket.Identity(),
		ConnectionId: rand.Text(),
	}
	logger := c.logger.With("station_id", socket.Identity())

	c.sockets.Store(conn.ConnectionId, socket)
	defer c.sockets.Delete(conn.ConnectionId)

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
	ctx context.Context, conn session16.Connection, socket *ocppjws.Conn,
) error {
	for {
		frame, err := socket.Read(ctx)
		if err != nil {
			return fmt.Errorf("read a frame: %w", err)
		}

		err = c.runner.Frame(ctx, conn, frame, time.Now())
		// After a malformed frame the connection goes on. After a fault of
		// the server it closes, and the station connects again.
		if err != nil && !errors.Is(err, session16.ErrMalformed) {
			return fmt.Errorf("handle a frame: %w", err)
		}
	}
}

var (
	_ session16.Sender = (*central)(nil)
	_ http.Handler     = (*ocppjws.Handler)(nil)
)
