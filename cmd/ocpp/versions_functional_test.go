//go:build !unit && !integration

package main

import (
	"context"
	"errors"
	"testing"

	"github.com/evcorehq/ocpp/grpcapi/command"
	"github.com/evcorehq/ocpp/grpcapi/data"
	"github.com/evcorehq/ocpp/link"
	"github.com/evcorehq/ocppapi/translate"
)

// oneRoute is the routes of a core with one station, or with a fault.
type oneRoute struct {
	link.Routes

	last link.Link
	err  error
}

func (r oneRoute) Link(context.Context, string) (link.Link, error) {
	return r.last, r.err
}

// routeOf returns the routes of a station whose last connection has the
// subprotocol.
func routeOf(subprotocol string, open bool) oneRoute {
	last := new(link.Link)
	last.Conn.Subprotocol = subprotocol
	last.Open = open

	return oneRoute{Routes: nil, last: *last, err: nil}
}

// sentVersion returns the version that the Command API gets for the station of
// routes.
func sentVersion(
	t *testing.T, routes link.Routes,
) (translate.Version, error) {
	t.Helper()

	server := new(link.Server)
	server.Routes = routes

	caller := new(commands)
	caller.server = server

	return caller.Version(t.Context(), stationID)
}

// keptVersion returns the version that the Data API gets for the station of
// routes.
func keptVersion(
	t *testing.T, routes link.Routes,
) (translate.Version, error) {
	t.Helper()

	return lastVersions{routes: routes}.LastVersion(t.Context(), stationID)
}

// The WebSocket connection of the station gives its OCPP version. The caller
// of the API never sends it.
func TestVersions(t *testing.T) {
	t.Parallel()

	for want, subprotocol := range subprotocols() {
		sent, sentErr := sentVersion(t, routeOf(subprotocol, true))
		kept, keptErr := keptVersion(t, routeOf(subprotocol, true))

		if sent != want || kept != want ||
			errors.Join(sentErr, keptErr) != nil {
			t.Errorf("%s: %s, %v and %s, %v; want %s",
				subprotocol, sent, sentErr, kept, keptErr, want)
		}
	}
}

// A closed connection takes no command, but it still says in which version the
// station reported its data.
func TestVersions_closed(t *testing.T) {
	t.Parallel()

	_, sentErr := sentVersion(t, routeOf(ocpp21, false))
	kept, keptErr := keptVersion(t, routeOf(ocpp21, false))

	if !errors.Is(sentErr, command.ErrNotConnected) ||
		kept != translate.OCPP21 || keptErr != nil {
		t.Errorf("closed: %v; %s, %v", sentErr, kept, keptErr)
	}
}

// Each fault has its own error.
func TestVersions_errors(t *testing.T) {
	t.Parallel()

	never := routeOf("", false)
	never.err = link.ErrOffline
	broken := routeOf("", false)
	broken.err = errStoreFault

	for name, test := range map[string]struct {
		routes     oneRoute
		sent, kept error
	}{
		"never connected": {never, command.ErrNotConnected, data.ErrNotFound},
		"broken store":    {broken, errStoreFault, errStoreFault},
		"other subprotocol": {
			routeOf("ocpp1.5", true), errSubprotocol, errSubprotocol,
		},
	} {
		_, sentErr := sentVersion(t, test.routes)
		_, keptErr := keptVersion(t, test.routes)

		if !errors.Is(sentErr, test.sent) || !errors.Is(keptErr, test.kept) {
			t.Errorf("%s: %v, %v; want %v, %v",
				name, sentErr, keptErr, test.sent, test.kept)
		}
	}
}
