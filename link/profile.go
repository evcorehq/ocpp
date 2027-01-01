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

// holdProfile keeps the old security profile of station in admitted when it is
// not certain that the station gets conn. The change of the profile then stays
// open, and the station can still go back to its old profile: "If the Charge
// Point was unable to connect to the Central System with the new profile, it
// SHOULD fall back to its old profile" (OCPP 1.6 Security Whitepaper,
// A05.FR.08). It returns the new profile when a Frame on conn can settle it.
//
// Two connections are not certain. One without a subprotocol ends at once
// (OCPP-J 1.6 section 3.2), so no Frame follows. The other is older than the
// gateway waits. Its gateway has refused it, unless the clocks differ.
func (s *Server) holdProfile(
	conn Conn,
	station, admitted registry.Station,
) (registry.Station, ocppsecurity.Profile) {
	profile := admitted.SecurityProfile
	if profile == station.SecurityProfile ||
		conn.Subprotocol != "" && !s.gaveUp(conn) {
		return admitted, noProfile
	}

	admitted.SecurityProfile = station.SecurityProfile
	admitted.ProfileChanges = station.ProfileChanges

	return admitted, profile
}

// gaveUp reports whether the gateway has refused the upgrade of conn by now.
func (s *Server) gaveUp(conn Conn) bool {
	made, ok := timeOf(conn.ConnectionID)

	return ok && now(s.Now).Sub(made) >= gatewayWait
}

// settleProfile makes the pending profile of conn the one that its station must
// connect with. A Frame on conn proves that the station got the connection, so
// "the Central System SHALL NOT allow the Charge Point to connect with a lower
// security profile anymore" (A05.FR.09).
//
// The registry comes first: when it fails, the profile still waits, and the
// Frame that comes again settles it.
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

	conn.PendingProfile = noProfile

	err = s.Routes.Open(ctx, conn)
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
