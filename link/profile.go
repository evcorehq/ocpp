package link

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/evcorehq/ocppcore/registry"
	"github.com/evcorehq/ocppsecurity"
)

// noProfile is [Conn.PendingProfile] when no profile waits.
const noProfile = ocppsecurity.ProfileNone

// gatewayWait is how long the gateway waits for a ConnectResult. Then it
// refuses the upgrade with HTTP 503 (docs/adr/0030 section 3).
const gatewayWait = 10 * time.Second

// settleAge is the age at which the gateway can have given up a Connect, as
// far as the core can tell. It is less than gatewayWait, because the clock of
// the core can be behind the one of the gateway, and then a Connect looks
// younger than it is.
const settleAge = gatewayWait / 2

// holdProfile keeps the old security profile of station in admitted, and
// returns the new one, which waits. The change of the profile stays open until
// the station has the connection, so the station can still go back: "If the
// Charge Point was unable to connect to the Central System with the new
// profile, it SHOULD fall back to its old profile" (OCPP 1.6 Security
// Whitepaper, A05.FR.08). A Connect can still fail after this, for example
// because the database goes away, or end at once because it has no subprotocol
// (OCPP-J 1.6 section 3.2).
func holdProfile(
	station, admitted registry.Station,
) (registry.Station, ocppsecurity.Profile) {
	profile := admitted.SecurityProfile
	if profile == station.SecurityProfile {
		return admitted, noProfile
	}

	admitted.SecurityProfile = station.SecurityProfile
	admitted.ProfileChanges = station.ProfileChanges

	return admitted, profile
}

// settleAccepted settles the profile of conn, which the core has accepted. When
// the Connect is not clearly young, the gateway can have refused the upgrade.
// Then only a Frame on conn settles it.
func (s *Server) settleAccepted(ctx context.Context, conn Conn) error {
	if s.gaveUp(conn) {
		return nil
	}

	return s.settleProfile(ctx, conn)
}

// gaveUp reports whether the gateway can have refused the upgrade of conn by
// now.
func (s *Server) gaveUp(conn Conn) bool {
	made, ok := timeOf(conn.ConnectionID)

	return ok && now(s.Now).Sub(made) >= settleAge
}

// settleProfile makes the pending profile of conn the one that its station must
// connect with. The station has the connection: the core accepted it in time,
// or a Frame came on it. So "the Central System SHALL NOT allow the Charge
// Point to connect with a lower security profile anymore" (A05.FR.09).
//
// The registry comes first: when it fails, the profile still waits, and the
// message that comes again settles it.
func (s *Server) settleProfile(ctx context.Context, conn Conn) error {
	if conn.PendingProfile == noProfile {
		return nil
	}

	err := s.Registry.Update(ctx, conn.StationID,
		func(station registry.Station) registry.Station {
			return withProfile(station, conn.PendingProfile)
		},
	)
	if err != nil && !errors.Is(err, registry.ErrUnknownStation) {
		return fmt.Errorf(wrapLink, err)
	}

	err = s.Routes.Settle(ctx, conn)
	if err != nil {
		return fmt.Errorf(wrapLink, err)
	}

	return nil
}

// withProfile returns the station after it connected with profile. It changes
// nothing when the change to profile is over, for example because the CSMS set
// another profile since. A change to a higher profile stays open.
func withProfile(
	station registry.Station,
	profile ocppsecurity.Profile,
) registry.Station {
	open := slices.ContainsFunc(station.ProfileChanges,
		func(change registry.ProfileChange) bool {
			return change.Profile == profile
		},
	)
	if !open || profile <= station.SecurityProfile {
		return station
	}

	station.SecurityProfile = profile
	station.ProfileChanges = slices.DeleteFunc(
		slices.Clone(station.ProfileChanges),
		func(change registry.ProfileChange) bool {
			return change.Profile <= profile
		},
	)

	return station
}
