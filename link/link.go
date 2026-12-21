package link

import (
	"context"
	"errors"

	"github.com/evcorehq/ocppapi/gateway"
)

// ErrOffline reports that a station has no open connection.
var ErrOffline = errors.New("station offline")

// Conn names one open connection of a station: the socket that a gateway
// node holds, and the subprotocol agreed for it.
type Conn struct {
	// StationID is the station identity as the station sent it in the URL
	// of this connection (OCPP-J 1.6 section 3.1.1). The core compares
	// identities without regard to case.
	StationID string
	// ConnectionID names the socket. The gateway gives every socket a new
	// one and never reuses it.
	ConnectionID string
	// GatewayID names the gateway node that holds the socket. The core
	// sends every message of the connection to that node.
	GatewayID string
	// Subprotocol is the WebSocket subprotocol agreed for the connection,
	// for example "ocpp1.6". It names the version engine.
	Subprotocol string
}

// Queue is the core side of the queue port that carries the gateway
// contract (docs/adr/0011). A backend implements it.
//
// The backend gives the messages of one station in order, to one core
// instance at a time. Delivery is at least once, so Receive can return the
// same message twice; the [Server] and the engines apply it once.
type Queue interface {
	// Receive waits for the next message from a gateway node: Connect,
	// Frame or Closed.
	Receive(ctx context.Context) (*gateway.GatewayMessage, error)
	// Publish puts a message for the gateway node gatewayID on the queue:
	// ConnectResult, Send or Close.
	Publish(
		ctx context.Context,
		gatewayID string,
		msg *gateway.CoreMessage,
	) error
}

// Engine is a version engine, as the core sees it: it takes the raw frames
// of the connections whose subprotocol it serves. It sends frames to the
// station through [Server.Send].
//
// Each method is called for one station at a time, in the order of the
// station's messages. A method can be called twice with the same input,
// because the queue delivers at least once.
type Engine interface {
	// Open starts the session of a connection that the core has accepted.
	Open(ctx context.Context, conn Conn) error
	// Frame handles one text frame that the station sent on conn.
	Frame(ctx context.Context, conn Conn, data []byte) error
	// Closed ends the session of conn: the socket closed, or a newer
	// connection of the station replaced it.
	Closed(ctx context.Context, conn Conn) error
}

// Routes keeps the open connection of each station. The key is the station
// identity, compared without regard to case. An implementation is safe for
// concurrent use.
type Routes interface {
	// Route returns the open connection of the station, or an error that
	// wraps ErrOffline.
	Route(ctx context.Context, stationID string) (Conn, error)
	// Save stores conn as the open connection of its station, in place of
	// any other.
	Save(ctx context.Context, conn Conn) error
	// Delete removes the route of the station only when its ConnectionID
	// equals connectionID, so that closing an older connection never
	// removes the route of a newer one. It reports whether it removed one.
	Delete(ctx context.Context, stationID, connectionID string) (bool, error)
}
