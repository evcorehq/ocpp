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
// A station connects only when [Station.Admit] lets it. Its security profile
// decides what it must show (OCPP 1.6 Security Whitepaper, section 2): nothing
// in profile 0, a password in profiles 1 and 2, and a client certificate in
// profile 3. The registry keeps a salted hash of the password, never the
// password (A01.FR.08).
//
// [Memory] is the store in memory. Package postgres holds the store of the
// core program.
package registry

import (
	"context"
	"errors"
)

// Errors of the registry.
var (
	// ErrUnknownStation reports that the registry has no station with the
	// given identity.
	ErrUnknownStation = errors.New("unknown station")
	// ErrStationExists reports that the registry already has a station with
	// the given identity.
	ErrStationExists = errors.New("station exists")
	// ErrRefused reports a connection request that does not match the
	// security profile or the password of the station.
	ErrRefused = errors.New("connection refused")
)

// Store keeps the registry. Every method compares identities without regard
// to case. An implementation is safe for concurrent use.
type Store interface {
	// Station returns the station with the given identity, or an error that
	// wraps ErrUnknownStation.
	Station(ctx context.Context, identity string) (Station, error)
	// Stations returns up to limit stations, ordered by identity, that come
	// after the identity after. Empty after means from the start.
	Stations(ctx context.Context, after string, limit int) ([]Station, error)
	// Create adds the station, or returns an error that wraps
	// ErrStationExists.
	Create(ctx context.Context, station Station) error
	// Update stores what change returns for the station with the given
	// identity. No other Update of that station runs in between. It returns
	// an error that wraps ErrUnknownStation when there is no such station.
	// change must not alter Station.Identity.
	Update(
		ctx context.Context,
		identity string,
		change func(Station) Station,
	) error
	// Delete removes the station from the registry, or returns an error that
	// wraps ErrUnknownStation. A store that keeps the history of the station
	// takes the identity and the personal data out of it (docs/adr/0033).
	Delete(ctx context.Context, identity string) error
}
