package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/evcorehq/ocpp/link"
	"github.com/evcorehq/ocpp/registry"
	"github.com/evcorehq/ocpp16/chargepoint"
	"github.com/evcorehq/ocpp16/credentials"
	"github.com/evcorehq/ocpp16/session"
	"github.com/evcorehq/ocppsecurity"
)

// credentials16 keeps the password and profile changes of OCPP 1.6 in the
// station registry.
type credentials16 struct {
	stations registry.Store
}

var _ credentials.Store = credentials16{stations: nil}

// ProposeAuthorizationKey implements credentials.Store.
func (c credentials16) ProposeAuthorizationKey(
	ctx context.Context,
	identity chargepoint.Identity,
	messageId string,
	hash ocppsecurity.KeyHash,
) error {
	return c.propose(ctx, identity,
		func(station registry.Station) registry.Station {
			return station.ProposeKey(messageId, hash)
		},
	)
}

// errNoCertificateSubject reports a change to security profile 3 that can
// only lock the station out: no certificate would fit.
var errNoCertificateSubject = fmt.Errorf(
	"%w: security profile 3 needs the certificate subject of the station",
	credentials.ErrInvalidValue,
)

// ProposeSecurityProfile implements credentials.Store.
func (c credentials16) ProposeSecurityProfile(
	ctx context.Context,
	identity chargepoint.Identity,
	messageId string,
	profile ocppsecurity.Profile,
) error {
	var refused bool

	err := c.propose(ctx, identity,
		func(station registry.Station) registry.Station {
			refused = !station.HasCertificateSubject() &&
				profile == ocppsecurity.ProfileTLSClientCertificate
			if refused {
				return station
			}

			return station.ProposeProfile(messageId, profile)
		},
	)
	if refused {
		return errors.Join(errNoCertificateSubject, err)
	}

	return err
}

// Accept implements credentials.Store.
func (c credentials16) Accept(
	ctx context.Context,
	identity chargepoint.Identity,
	messageId string,
) error {
	return c.settle(ctx, identity,
		func(station registry.Station) registry.Station {
			return station.Accept(messageId)
		},
	)
}

// Discard implements credentials.Store.
func (c credentials16) Discard(
	ctx context.Context,
	identity chargepoint.Identity,
	messageId string,
) error {
	return c.settle(ctx, identity,
		func(station registry.Station) registry.Station {
			return station.Discard(messageId)
		},
	)
}

// propose opens a change. A station that the registry does not know has no
// connection either.
func (c credentials16) propose(
	ctx context.Context,
	identity chargepoint.Identity,
	change func(registry.Station) registry.Station,
) error {
	err := c.stations.Update(ctx, string(identity), change)
	if errors.Is(err, registry.ErrUnknownStation) {
		return fmt.Errorf(wrapRunner, session.ErrOffline, err)
	}

	//nolint:wrapcheck // the store names its faults.
	return err
}

// settle ends a change. A station that was removed has none.
func (c credentials16) settle(
	ctx context.Context,
	identity chargepoint.Identity,
	change func(registry.Station) registry.Station,
) error {
	err := c.stations.Update(ctx, string(identity), change)
	if errors.Is(err, registry.ErrUnknownStation) {
		return nil
	}

	//nolint:wrapcheck // the store names its faults.
	return err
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
