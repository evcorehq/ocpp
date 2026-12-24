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
// [Memory] is the store in memory. Package postgres holds the store of the
// core program.
//
// Proposal: the fields of [Station] and the methods of [Store] are a
// skeleton. The credentials and the facts that the security profiles need
// come with the Administration API.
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
	// (OCPP-J section 3.1.1), as the station sent it.
	//
	// The registry compares identities without regard to case: "CS001"
	// and "cs001" are one station. In OCPP 2.0.1 and 2.1 the identity is
	// an identifierString, which is case-insensitive (Part 2, primitive
	// datatypes). OCPP 1.6 states no case rule, so 1.6 follows the same
	// rule: one registry serves every version, and a station keeps its
	// identity when it moves from 1.6 to 2.x.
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
	// Station returns the station with the given identity, compared
	// without regard to case, or an error that wraps ErrUnknownStation.
	Station(ctx context.Context, identity string) (Station, error)
	// Save adds the station, or replaces the station with the same
	// identity, compared without regard to case.
	Save(ctx context.Context, station Station) error
}
