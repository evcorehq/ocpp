package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/evcorehq/ocpp/grpcapi/data"
	"github.com/evcorehq/ocpp/link"
	"github.com/evcorehq/ocppapi/translate"
	"github.com/evcorehq/ocppcore/engine"
)

// errSubprotocol reports a connection with a subprotocol of no OCPP version.
var errSubprotocol = errors.New("subprotocol of an unknown OCPP version")

// subprotocols returns the WebSocket subprotocol of each OCPP version (OCPP-J
// 1.6, section 3.1.2; OCPP 2.1 Part 4, section 3.1.2).
func subprotocols() map[translate.Version]string {
	return map[translate.Version]string{
		translate.OCPP16:  engine.OCPP16,
		translate.OCPP201: engine.OCPP201,
		translate.OCPP21:  engine.OCPP21,
	}
}

// versionOf returns the OCPP version of a WebSocket subprotocol. The station
// and the gateway agreed on it when the connection opened.
func versionOf(subprotocol string) (translate.Version, error) {
	for version, known := range subprotocols() {
		if known == subprotocol {
			return version, nil
		}
	}

	return "", fmt.Errorf("%w: %q", errSubprotocol, subprotocol)
}

// lastVersions is the data.Versions of the core: the routes keep the last
// connection of each station.
type lastVersions struct {
	routes link.Routes
}

// LastVersion implements data.Versions.
func (l lastVersions) LastVersion(
	ctx context.Context,
	stationID string,
) (translate.Version, error) {
	last, err := l.routes.Link(ctx, stationID)
	if errors.Is(err, link.ErrOffline) {
		return "", fmt.Errorf("%w: %q never connected",
			data.ErrNotFound, stationID)
	}

	if err != nil {
		return "", err //nolint:wrapcheck // the store names its faults.
	}

	return versionOf(last.Conn.Subprotocol)
}
