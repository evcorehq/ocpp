package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/evcorehq/ocpp/grpcapi/command"
	"github.com/evcorehq/ocpp/link"
	"github.com/evcorehq/ocpp/session"
	"github.com/evcorehq/ocppapi/translate"
	"github.com/evcorehq/ocppcore/engine"
	"github.com/evcorehq/ocppsecurity"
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
	// allowProfile0 is the setting OCPP_ALLOW_SECURITY_PROFILE_0.
	allowProfile0 bool
}

var _ link.Engine = (*versionEngine)(nil)

// Allows implements [link.Engine].
func (e versionEngine) Allows(stationID string) bool {
	return e.rules().Allows(e.subprotocol, stationID)
}

// AllowsProfile implements [link.Engine]. OCPP 1.6 is valid without security.
// OCPP 2.0.1 and 2.1 without it are "NOT considered a valid OCPP 2.0.1
// implementation" (Part 2, section A 1.3), so only the setting for labs allows
// that (docs/adr/0047).
func (e versionEngine) AllowsProfile(
	ctx context.Context,
	conn link.Conn,
	profile ocppsecurity.Profile,
) bool {
	if profile != ocppsecurity.ProfileNone ||
		e.subprotocol == engine.OCPP16 || e.allowProfile0 {
		return true
	}

	const text = "station refused: OCPP 2.0.1 and 2.1 need security profile " +
		"1, 2 or 3"

	trace.SpanFromContext(ctx).AddEvent(text)
	e.logger.WarnContext(ctx, text,
		slog.String(stationKey, conn.StationID),
		slog.String("subprotocol", conn.Subprotocol),
	)

	return false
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

// commands is the Caller of the Command service: it sends the commands of the
// API through the sessions of the stations.
type commands struct {
	server *link.Server
	record *messages
	runner *session.Runner
	// rules returns the rules of the OCPP versions.
	rules func() *engine.Engine
	// stopping is closed when the core stops and no command may wait longer.
	stopping <-chan struct{}
}

var _ command.Caller = (*commands)(nil)

// Version implements command.Caller: the open connection of the station gives
// its OCPP version.
func (c commands) Version(
	ctx context.Context,
	stationID string,
) (translate.Version, error) {
	conn, err := c.server.Route(ctx, stationID)
	if errors.Is(err, link.ErrOffline) {
		return "", fmt.Errorf(wrapRunner, command.ErrNotConnected, err)
	}

	if err != nil {
		return "", err //nolint:wrapcheck // the link names its faults.
	}

	return versionOf(conn.Subprotocol)
}

// Call implements command.Caller. It gives the errors of the session as the
// ones of the Command service. The error of ctx passes as it is. A command that
// still waits when the core stops has no answer: the station may run it.
func (c commands) Call(
	ctx context.Context,
	stationID string,
	version translate.Version,
	frame []byte,
) ([]byte, error) {
	subprotocol := subprotocols()[version]

	call, err := c.rules().Read(subprotocol, frame)
	if err != nil {
		return nil, fmt.Errorf(wrapCommand, err)
	}

	ctx, end := context.WithCancelCause(ctx)
	defer end(nil)

	go func() {
		select {
		case <-c.stopping:
			end(session.ErrNoAnswer)
		case <-ctx.Done():
		}
	}()

	answer, err := c.record.sent(ctx, session.Command{
		StationID: stationID, Subprotocol: subprotocol, Call: call,
	}, c.runner.Call)
	if err != nil {
		return nil, commandError(err)
	}

	return answer.Frame, nil
}

// commandError returns err as an error of the Command service.
func commandError(err error) error {
	if errors.Is(err, session.ErrInvalidAnswer) {
		return fmt.Errorf(wrapRunner, command.ErrInvalidAnswer, err)
	}

	//nolint:exhaustive // The other outcomes have no error of the service.
	switch outcomeOf(err) {
	case offline:
		return fmt.Errorf(wrapRunner, command.ErrNotConnected, err)
	case notSent:
		return fmt.Errorf(wrapRunner, command.ErrNotSent, err)
	case noAnswer:
		return fmt.Errorf(wrapRunner, command.ErrNoAnswer, err)
	case notAllowed:
		return fmt.Errorf(wrapRunner, notAllowedError(err), err)
	default:
		return fmt.Errorf(wrapCommand, err)
	}
}

// notAllowedError returns the error of the Command service for a command that
// OCPP does not allow.
func notAllowedError(err error) error {
	switch {
	case errors.Is(err, engine.ErrNotAccepted):
		return command.ErrNotAccepted
	case errors.Is(err, engine.ErrAlreadyAccepted):
		return command.ErrAlreadyAccepted
	case errors.Is(err, engine.ErrTooManyPasswords):
		return command.ErrTooManyPasswords
	default:
		return command.ErrInvalidCall
	}
}
