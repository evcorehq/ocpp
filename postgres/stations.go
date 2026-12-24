package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/evcorehq/ocpp/postgres/gen"
	"github.com/evcorehq/ocpp/registry"
)

// Stations is the [registry.Store] on the table station. Build it with
// [NewStations]. It is safe for concurrent use.
type Stations struct {
	queries *gen.Queries
}

var _ registry.Store = (*Stations)(nil)

// errSecurityProfile reports a security profile that the spec does not
// have: the profiles run from 1 to 3, and 0 means none recorded.
var errSecurityProfile = errors.New("security profile out of range")

// The range of registry.Station.SecurityProfile.
const (
	noSecurityProfile      = 0
	highestSecurityProfile = 3
)

// NewStations returns the station registry on database.
func NewStations(database *sql.DB) *Stations {
	return &Stations{queries: gen.New(database)}
}

// Station implements [registry.Store].
func (s *Stations) Station(
	ctx context.Context,
	identity string,
) (registry.Station, error) {
	row, err := s.queries.GetStation(ctx, identity)
	if errors.Is(err, sql.ErrNoRows) {
		return registry.Station{}, fmt.Errorf(
			"postgres: %q: %w", identity, registry.ErrUnknownStation,
		)
	}

	if err != nil {
		return registry.Station{}, fmt.Errorf("postgres: get station: %w", err)
	}

	return registry.Station{
		Identity:        row.Identity,
		Subprotocol:     row.Subprotocol,
		SecurityProfile: int(row.SecurityProfile),
	}, nil
}

// Save implements [registry.Store].
func (s *Stations) Save(ctx context.Context, station registry.Station) error {
	profile := station.SecurityProfile
	if profile < noSecurityProfile || profile > highestSecurityProfile {
		return fmt.Errorf(
			"postgres: %q: %w: %d",
			station.Identity, errSecurityProfile, profile,
		)
	}

	err := s.queries.PutStation(ctx, gen.PutStationParams{
		Identity:        station.Identity,
		Subprotocol:     station.Subprotocol,
		SecurityProfile: int16(profile),
	})
	if err != nil {
		return fmt.Errorf("postgres: put station: %w", err)
	}

	return nil
}
