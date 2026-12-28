package link

import (
	"context"
	"errors"
	"time"
)

// ErrOffline reports that a station has no open connection.
var ErrOffline = errors.New("station offline")

// ErrRefused reports that a station may not keep its connection. An [Engine]
// returns an error that wraps it from Frame, and the server closes the
// connection.
var ErrRefused = errors.New("station refused")

// Conn names one open connection of a station: the socket that a gateway
// node holds, and the subprotocol agreed for it.
type Conn struct {
	// StationID is the station identity as the station sent it in the URL
	// of this connection (OCPP-J 1.6 section 3.1.1). The core compares
	// identities without regard to case.
	StationID string
	// ConnectionID names the socket: a UUID of version 7 that the gateway
	// node makes for each socket and never reuses (docs/adr/0030 section
	// 1). Its text order is its time order.
	ConnectionID string
	// GatewayID names the gateway node that holds the socket. The core
	// sends every message of the connection to that node.
	GatewayID string
	// BootID names the run of the gateway node that holds the socket: a UUID
	// of version 7. A node that starts again has another one, and no longer
	// has the socket.
	BootID string
	// Subprotocol is the WebSocket subprotocol agreed for the connection,
	// for example "ocpp1.6". It names the version engine.
	Subprotocol string
}

// Frame is one text frame that a station sent.
type Frame struct {
	// Data is the payload of the frame, byte for byte as received.
	Data []byte
	// ReceivedAt is when the gateway read the frame from the socket: the
	// time of receipt of the message (OCPP 1.6 section 6.47). When the
	// gateway gave none, it is when the core took the frame from the
	// queue.
	ReceivedAt time.Time
}

// Engine is a version engine, as the core sees it: it takes the raw frames
// of the connections whose subprotocol it serves. It sends frames to the
// station through [Server.Send].
//
// Each method is called for one station at a time, in the order of the
// station's messages. A method can be called twice with the same input,
// because the queue delivers at least once and the server calls Open
// again for a repeated Connect. Each method must apply its input once.
type Engine interface {
	// Allows reports whether the OCPP version of the engine allows the
	// station identity. The server refuses a station with another one with
	// HTTP 404, before it opens a connection.
	Allows(stationID string) bool
	// Open starts the session of a connection. The server calls it before
	// it accepts the connection, so a failed Open refuses nothing: the
	// Connect is delivered again.
	Open(ctx context.Context, conn Conn) error
	// Frame handles one text frame that the station sent on conn. When the
	// error wraps ErrRefused, the server closes conn with code 1008 (policy
	// violation) and calls Closed.
	Frame(ctx context.Context, conn Conn, frame Frame) error
	// Closed ends the session of conn: the socket closed, its gateway node
	// is gone, or a newer connection of the station replaced it.
	Closed(ctx context.Context, conn Conn, closure Closure) error
}

// Closure tells how a connection closed.
type Closure struct {
	// Reason is the close reason; empty when there was none.
	Reason string
	// Code is the WebSocket close code (RFC 6455 section 7.4). It is 1006
	// when the connection dropped without a close frame, or when its
	// gateway node is gone.
	Code uint16
}

// Link is the last connection of a station that the core knows: open,
// or closed (docs/adr/0030 section 4). The closed record keeps a late
// message of that connection from opening it again.
type Link struct {
	// Conn is the connection.
	Conn Conn
	// Open is false once the connection closed, its gateway node is gone,
	// or a newer connection replaced it.
	Open bool
}

// Routes keeps the last connection of each station of one operator, open or
// closed. The key is the station identity, compared without regard to case. An
// implementation is safe for concurrent use.
type Routes interface {
	// Link returns the last connection of the station, or an error that
	// wraps ErrOffline when the store has none.
	Link(ctx context.Context, stationID string) (Link, error)
	// Node returns the open connections that the gateway node holds, in
	// no order.
	Node(ctx context.Context, gatewayID string) ([]Conn, error)
	// Connected returns which of the stations have an open connection.
	Connected(
		ctx context.Context,
		stationIDs []string,
	) (map[string]bool, error)
	// Open stores conn as the open connection of its station, in place of
	// any other.
	Open(ctx context.Context, conn Conn) error
	// Close marks conn closed, only when it is the last connection of its
	// station, so that closing an older connection never touches a newer
	// one. It reports whether it closed an open connection.
	Close(ctx context.Context, conn Conn) (bool, error)
}
