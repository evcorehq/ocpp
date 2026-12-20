// Package registry holds the station registry of the core: the stations
// the engine knows, with the facts it needs before a version engine takes
// over.
//
// The registry is shared by all OCPP versions, so it uses no version's
// types. A station is a Charge Point in OCPP 1.6 and a Charging Station in
// OCPP 2.0.1 and 2.1; the registry calls both a station. Its key is the
// identity from the last segment of the websocket URL path (OCPP-J 1.6 and
// 2.x, section 3.1.1). The caller checks the identity with the OCPP-J
// library of the station's version before it reaches the registry.
//
// The registry stores no idTag and no business data: those stay with the
// CSMS (docs/adr/0002, docs/adr/0016).
//
// Proposal: the fields of [Station] and the methods of [Store] are the
// M0 skeleton. M1 and M2 add the credentials and the facts the security
// profiles need, and a PostgreSQL store.
package registry

import (
	"context"
	"errors"
)

// ErrUnknownStation reports that the registry has no station with the
// given identity.
var ErrUnknownStation = errors.New("unknown station")

// Station is one station that the engine knows.
type Station struct {
	// Identity is the station identity from the websocket URL path
	// (OCPP-J section 3.1.1).
	Identity string
	// Subprotocol is the websocket subprotocol of the station's last
	// connection, for example "ocpp1.6", "ocpp2.0.1" or "ocpp2.1". It
	// picks the version engine. Empty: the station has not connected yet.
	Subprotocol string
	// SecurityProfile is the highest security profile the station has
	// used (1, 2 or 3). 0: none recorded yet.
	SecurityProfile int
}

// Store keeps the registry. An implementation is safe for concurrent use.
type Store interface {
	// Station returns the station with the given identity, or an error
	// that wraps ErrUnknownStation.
	Station(ctx context.Context, identity string) (Station, error)
	// Save adds the station, or replaces the station with the same
	// identity.
	Save(ctx context.Context, station Station) error
}
