//go:build !unit && !integration

package link

import (
	"errors"
	"testing"
	"time"

	"github.com/evcorehq/ocppcore/registry"
	"github.com/evcorehq/ocppsecurity"
)

// profileStation is a station on profile 0 that accepted a change to profile 1.
func profileStation(t *testing.T) (registry.Station, string) {
	t.Helper()

	added, header := protected(t)

	return added.SetProfile(ocppsecurity.ProfileNone).
		ProposeProfile(registry.Call{
			MessageID: "change-1", Action: "ChangeConfiguration",
		}, "", ocppsecurity.ProfileBasic), header
}

// Security Whitepaper A05.FR.08: a Charge Point that was unable to connect with
// the new profile falls back to its old one. Here the gateway refused the
// upgrade with HTTP 503 after 10 seconds, because no core ran. Then the core
// handles the Connect.
func TestHandle_profileChangeWhileCoreAway(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	lateConnect(t, fix, gatewayWait)

	gone := closedMsg(firstConn, gatewayA)
	gone.StationId = secured
	fix.handle(t, gone)
	fix.handle(t, connectMsg(secured, newerConn, gatewayA, ocpp16))
	wantAccepted(t, fix.next(t, gatewayA), ocpp16)
}

// The handshake with no agreed subprotocol ends at once (OCPP-J 1.6 section
// 3.2): the station did not connect, so the old profile stays right.
func TestHandle_profileChangeWithoutSubprotocol(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	added, header := profileStation(t)
	fix.add(t, added)

	msg := connectMsg(secured, firstConn, gatewayA, "ocpp1.5")
	msg.GetConnect().Authorization = header
	fix.handle(t, msg)
	wantAccepted(t, fix.next(t, gatewayA), "")
	fix.handle(t, connectMsg(secured, newerConn, gatewayA, ocpp16))
	wantAccepted(t, fix.next(t, gatewayA), ocpp16)
}

// lateConnect lets the station of profileStation connect with its new profile
// at age after the gateway made the connection.
func lateConnect(t *testing.T, fix fixture, age time.Duration) {
	t.Helper()

	added, header := profileStation(t)
	fix.add(t, added)

	fix.server.Now = func() time.Time {
		return time.UnixMilli(madeAt).Add(age)
	}

	msg := connectMsg(secured, firstConn, gatewayA, ocpp16)
	msg.GetConnect().Authorization = header
	fix.handle(t, msg)
	wantAccepted(t, fix.next(t, gatewayA), ocpp16)
}

// How many changes of the profile are open.
const (
	settled   = 0
	oneChange = 1
)

// wantProfile checks the security profile of the station in the registry, and
// how many changes of it are open.
func wantProfile(
	t *testing.T,
	fix fixture,
	profile ocppsecurity.Profile,
	changes int,
) {
	t.Helper()

	got, err := fix.registry.Station(t.Context(), secured)
	if err != nil {
		t.Fatalf("Station: %v", err)
	}

	if got.SecurityProfile != profile || len(got.ProfileChanges) != changes {
		t.Errorf("profile %d, %d open changes; want %d, %d",
			got.SecurityProfile, len(got.ProfileChanges), profile, changes)
	}
}

// Security Whitepaper A05.FR.09: after a successful connection with the new
// profile, the old one is refused. A Connect younger than settleAge, half of
// the wait of the gateway, has a socket for certain. An older one settles
// nothing yet.
func TestHandle_profileAgeOfConnect(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		age     time.Duration
		profile ocppsecurity.Profile
		changes int
	}{
		"in time": {
			settleAge - time.Millisecond, ocppsecurity.ProfileBasic, settled,
		},
		"clock of the core behind": {
			settleAge, ocppsecurity.ProfileNone, oneChange,
		},
		"gateway gone": {gatewayWait, ocppsecurity.ProfileNone, oneChange},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fix := newFixture(t)
			lateConnect(t, fix, test.age)
			wantProfile(t, fix, test.profile, test.changes)
		})
	}
}

// The core takes a Connect in time, and then fails, for example because the
// database or the queue goes away. The gateway refuses the upgrade, so the
// station did not connect and can go back to its old profile (A05.FR.08).
func TestHandle_profileChangeOfFailedConnect(t *testing.T) {
	t.Parallel()

	for name, breakPart := range map[string]func(fixture, error){
		"session": func(fix fixture, err error) { fix.engine.err = err },
		"answer":  func(fix fixture, err error) { fix.queue.publishErr = err },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fix := newFixture(t)
			added, header := profileStation(t)
			fix.add(t, added)

			msg := connectMsg(secured, firstConn, gatewayA, ocpp16)
			msg.GetConnect().Authorization = header

			breakPart(fix, errBroken)

			err := fix.server.Handle(t.Context(), msg)
			if !errors.Is(err, errBroken) {
				t.Fatalf(wantBroken, err)
			}

			breakPart(fix, nil)

			fix.server.Now = func() time.Time {
				return time.UnixMilli(madeAt).Add(gatewayWait)
			}
			fix.handle(t, msg)
			wantAccepted(t, fix.next(t, gatewayA), ocpp16)
			wantProfile(t, fix, ocppsecurity.ProfileNone, oneChange)
		})
	}
}

// The clock of the gateway can be behind, so a slow Connect can have a socket.
// Its first frame proves that, and ends the old profile (A05.FR.09).
func TestHandle_firstFrameSettlesProfile(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	lateConnect(t, fix, gatewayWait)
	fix.handle(t, frameMsg(secured, firstConn, gatewayA))
	wantProfile(t, fix, ocppsecurity.ProfileBasic, settled)

	route, err := fix.server.Route(t.Context(), secured)
	if err != nil || route.PendingProfile != noProfile {
		t.Errorf("Route: %+v, %v; want no pending profile", route, err)
	}

	fix.handle(t, connectMsg(secured, newerConn, gatewayA, ocpp16))
	wantResult(t, fix.next(t, gatewayA), statusUnauthorized)
}

// SetProfile of the CSMS ends the open change. A late first frame does not
// bring the profile of that change back.
func TestHandle_firstFrameAfterSetProfile(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	lateConnect(t, fix, gatewayWait)

	err := fix.registry.Update(t.Context(), secured,
		func(s registry.Station) registry.Station {
			return s.SetProfile(ocppsecurity.ProfileNone)
		},
	)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}

	fix.handle(t, frameMsg(secured, firstConn, gatewayA))
	wantProfile(t, fix, ocppsecurity.ProfileNone, settled)
}
