package link

import (
	"context"
	"errors"
	"time"

	"github.com/evcorehq/ocppsecurity"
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
	// PendingProfile is the new security profile that the station used for
	// this connection, when its Connect came so late that the gateway had
	// probably refused it. The first Frame makes it the profile of the
	// station. Profile 0: nothing waits.
	PendingProfile ocppsecurity.Profile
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
// Open and Frame are called for one station at a time, in the order of the
// station's messages. Closed can come beside them, because [Hub.CheckNodes]
// does not wait for the turn of the station. A method can be called twice with
// the same input, because the queue delivers at least once and the server calls
// Open again for a repeated Connect. Each method must apply its input once.
type Engine interface {
	// Allows reports whether the OCPP version of the engine allows the
	// station identity. The server refuses a station with another one with
	// HTTP 404, before it opens a connection.
	Allows(stationID string) bool
	// AllowsProfile reports whether the version lets the station of conn
	// connect with the security profile. The registry has checked before that
	// the station uses it.
	AllowsProfile(
		ctx context.Context, conn Conn, profile ocppsecurity.Profile,
	) bool
	// Open starts the session of a connection. The server calls it before
	// it accepts the connection, so a failed Open refuses nothing: the
	// Connect is delivered again.
	Open(ctx context.Context, conn Conn) error
	// Frame handles one text frame that the station sent on conn. When the
	// error wraps ErrRefused, the server closes conn with code 1008 (policy
	// violation) and calls Closed. When the engine has no session of conn, the
	// error wraps ocppcore.ErrNoSession and the engine changed nothing. The
	// server then calls Open and Frame again, if conn is still open.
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
