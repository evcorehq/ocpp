package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/evcorehq/ocpp/link"
	"github.com/evcorehq/ocpp/registry"
	"github.com/evcorehq/ocppsecurity"
)

// errNoCertificateSubject reports a change to security profile 3 that can
// only lock the station out: no certificate would fit.
var errNoCertificateSubject = errors.New(
	"security profile 3 needs the certificate subject of the station",
)

// credentialChanges keeps the changes of passwords and profiles that the
// CSMS sends to the stations, of every version, in the station registry.
type credentialChanges struct {
	stations registry.Store
}

// proposeKey opens a change of the password.
func (c credentialChanges) proposeKey(
	ctx context.Context,
	stationID string,
	messageID string,
	hash ocppsecurity.KeyHash,
) error {
	//nolint:wrapcheck // the store names its faults.
	return c.stations.Update(ctx, stationID,
		func(station registry.Station) registry.Station {
			return station.ProposeKey(messageID, hash)
		},
	)
}

// proposeProfile opens a change of the security profile. It fails with
// errNoCertificateSubject when no certificate fits the station.
func (c credentialChanges) proposeProfile(
	ctx context.Context,
	stationID string,
	messageID string,
	profile ocppsecurity.Profile,
) error {
	var refused bool

	err := c.stations.Update(ctx, stationID,
		func(station registry.Station) registry.Station {
			refused = !station.HasCertificateSubject() &&
				profile == ocppsecurity.ProfileTLSClientCertificate
			if refused {
				return station
			}

			return station.ProposeProfile(messageID, profile)
		},
	)
	if refused {
		return errors.Join(errNoCertificateSubject, err)
	}

	//nolint:wrapcheck // the store names its faults.
	return err
}

// raiseProfile is proposeProfile for a profile above the one of the station.
// It ignores another one: an OCPP 2.0.1 network profile can hold the
// security profile that the station has.
func (c credentialChanges) raiseProfile(
	ctx context.Context,
	stationID string,
	messageID string,
	profile ocppsecurity.Profile,
) error {
	station, err := c.stations.Station(ctx, stationID)
	if err != nil || profile <= station.SecurityProfile {
		//nolint:wrapcheck // the store names its faults.
		return err
	}

	return c.proposeProfile(ctx, stationID, messageID, profile)
}

// accept ends a change that the station accepted.
func (c credentialChanges) accept(
	ctx context.Context,
	stationID string,
	messageID string,
) error {
	return c.settle(ctx, stationID,
		func(station registry.Station) registry.Station {
			return station.Accept(messageID)
		},
	)
}

// discard ends a change that the station refused.
func (c credentialChanges) discard(
	ctx context.Context,
	stationID string,
	messageID string,
) error {
	return c.settle(ctx, stationID,
		func(station registry.Station) registry.Station {
			return station.Discard(messageID)
		},
	)
}

// settle ends a change. A station that was removed has none.
func (c credentialChanges) settle(
	ctx context.Context,
	stationID string,
	change func(registry.Station) registry.Station,
) error {
	err := c.stations.Update(ctx, stationID, change)
	if errors.Is(err, registry.ErrUnknownStation) {
		return nil
	}

	//nolint:wrapcheck // the store names its faults.
	return err
}

// proposal returns the error of a change with the errors of the engine that
// sends it: offline for a station that the registry does not know, because it
// has no connection either, and invalid for a value that is not sent.
func proposal(err, offline, invalid error) error {
	switch {
	case errors.Is(err, registry.ErrUnknownStation):
		return fmt.Errorf(wrapRunner, offline, err)
	case errors.Is(err, errNoCertificateSubject):
		return fmt.Errorf(wrapRunner, invalid, err)
	default:
		return err
	}
}

// adminLink is the admin.Link of the core: the routes tell which stations
// are connected, and the server removes a station.
type adminLink struct {
	link.Routes

	server *link.Server
}

// Remove implements admin.Link.
func (l adminLink) Remove(ctx context.Context, stationID string) error {
	//nolint:wrapcheck // the server names its faults.
	return l.server.Remove(ctx, stationID)
}
