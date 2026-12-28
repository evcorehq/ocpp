package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/evcorehq/ocpp/link"
	"github.com/evcorehq/ocpp/session"
	"github.com/evcorehq/ocppcore/engine"
	"go.opentelemetry.io/otel/trace"
)

// connectionEvents saves the events of the connections of one OCPP version,
// once for each connection.
type connectionEvents interface {
	opened(ctx context.Context, conn link.Conn) error
	closed(ctx context.Context, conn link.Conn, closure link.Closure) error
}

// versionEngine is the engine of one OCPP version for the gateway link: the
// sessions of its connections, and the events of the connections.
type versionEngine struct {
	runner *session.Runner
	// rules returns the rules of the OCPP versions.
	rules       func() *engine.Engine
	events      connectionEvents
	logger      *slog.Logger
	subprotocol string
}

var _ link.Engine = (*versionEngine)(nil)

// Allows implements [link.Engine].
func (e versionEngine) Allows(stationID string) bool {
	return e.rules().Allows(e.subprotocol, stationID)
}

// Open starts the session, then saves the event of the new connection.
func (e versionEngine) Open(ctx context.Context, conn link.Conn) error {
	if !e.takes(ctx, conn) {
		return nil
	}

	err := e.runner.Open(ctx, sessionOf(conn))
	if err != nil {
		return err //nolint:wrapcheck // Runner names its faults.
	}

	return e.events.opened(ctx, conn)
}

// Frame passes a frame to the session. A fault in a frame that is handled is
// logged: an error would make the queue deliver the frame again.
func (e versionEngine) Frame(
	ctx context.Context,
	conn link.Conn,
	frame link.Frame,
) error {
	if !e.takes(ctx, conn) {
		return nil
	}

	err := e.runner.Frame(ctx, sessionOf(conn), frame.Data, frame.ReceivedAt)

	_, malformed := errors.AsType[*engine.MalformedError](err)

	switch {
	case errors.Is(err, engine.ErrWrongSerialNumber):
		// The CSMS closes the connection (B01.FR.12).
		return fmt.Errorf(wrapRunner, link.ErrRefused, err)
	case !errors.Is(err, session.ErrHandled):
		return err //nolint:wrapcheck // Runner names its faults.
	case malformed:
		warnFrame(ctx, e.logger, conn, "malformed frame dropped", err)
	case errors.Is(err, engine.ErrResultRefused):
		warnFrame(
			ctx, e.logger, conn, "the station refused a CALLRESULT", err,
		)
	case errors.Is(err, engine.ErrDropped):
		// The record of the message has logged it.
	default:
		warnFrame(ctx, e.logger, conn, "frame handled with a fault", err)
	}

	return nil
}

// Closed ends the session, then saves the event of the closed connection.
func (e versionEngine) Closed(
	ctx context.Context,
	conn link.Conn,
	closure link.Closure,
) error {
	if !e.takes(ctx, conn) {
		return nil
	}

	err := e.runner.Closed(ctx, sessionOf(conn))
	if err != nil {
		return err //nolint:wrapcheck // Runner names its faults.
	}

	return e.events.closed(ctx, conn, closure)
}

// takes reports whether the OCPP version allows the identity of conn.
//
// The server opens no connection for an identity that Allows refuses. A message
// that still has one is logged and dropped: an error would only make the queue
// deliver it again.
func (e versionEngine) takes(ctx context.Context, conn link.Conn) bool {
	if e.Allows(conn.StationID) {
		return true
	}

	const text = "identity not allowed in the OCPP version"

	trace.SpanFromContext(ctx).AddEvent(text)
	e.logger.With(connAttrs(ctx)...).WarnContext(ctx, text,
		slog.String(stationKey, conn.StationID),
		slog.String("subprotocol", conn.Subprotocol),
	)

	return false
}

// sessionOf returns the session connection of a link connection.
func sessionOf(conn link.Conn) session.Connection {
	return session.Connection{
		StationID:    conn.StationID,
		ConnectionID: conn.ConnectionID,
		Subprotocol:  conn.Subprotocol,
	}
}

// sender writes the frames of the sessions through the gateway link.
type sender struct {
	server *link.Server
}

// Send implements [session.Sender].
func (s sender) Send(
	ctx context.Context,
	conn session.Connection,
	frame []byte,
) error {
	route, err := s.server.Route(ctx, conn.StationID)
	if err == nil && route.ConnectionID != conn.ConnectionID {
		err = link.ErrOffline
	}

	if err == nil {
		err = s.server.Send(ctx, route, frame)
	}

	if errors.Is(err, link.ErrOffline) {
		return fmt.Errorf(wrapRunner, session.ErrOffline, err)
	}

	return err //nolint:wrapcheck // the link names its faults.
}

// commands sends the commands of the API through the sessions of the
// stations.
type commands struct {
	record *messages
	runner *session.Runner
	// rules returns the rules of the OCPP versions.
	rules func() *engine.Engine
}

// commandErrors are the errors with which the Command service of an OCPP
// version tells why a command has no answer.
type commandErrors struct {
	notConnected, noAnswer, invalid, notAccepted error
}

// send sends frame, a CALL of the OCPP version of subprotocol, to the station
// and returns the frame that answers it. It gives the errors of the session as
// the ones in failures. The error of ctx passes as it is.
func (c commands) send(
	ctx context.Context,
	subprotocol, stationID string,
	frame []byte,
	failures commandErrors,
) ([]byte, error) {
	call, err := c.rules().Read(subprotocol, frame)
	if err != nil {
		return nil, fmt.Errorf(wrapCommand, err)
	}

	answer, err := c.record.sent(ctx, session.Command{
		StationID: stationID, Subprotocol: subprotocol, Call: call,
	}, c.runner.Call)
	if err != nil {
		return nil, failures.of(err)
	}

	return answer.Frame, nil
}

// of returns err as an error of the Command service.
func (f commandErrors) of(err error) error {
	//nolint:exhaustive // The other outcomes have no error of the service.
	switch outcomeOf(err) {
	case offline:
		return fmt.Errorf(wrapRunner, f.notConnected, err)
	case noAnswer:
		return fmt.Errorf(wrapRunner, f.noAnswer, err)
	case notAllowed:
		if errors.Is(err, engine.ErrNotAccepted) {
			return fmt.Errorf(wrapRunner, f.notAccepted, err)
		}

		return fmt.Errorf(wrapRunner, f.invalid, err)
	default:
		return fmt.Errorf(wrapCommand, err)
	}
}
