package main

import (
	"context"

	"github.com/evcorehq/ocpp/session21"
	"github.com/evcorehq/ocpp21/credentials"
	"github.com/evcorehq/ocpp21j"
	"github.com/evcorehq/ocppsecurity"
)

// credentials21 keeps the password and profile changes of OCPP 2.1 in the
// station registry.
type credentials21 struct {
	changes credentialChanges
}

var _ credentials.Store = credentials21{
	changes: credentialChanges{stations: nil},
}

// ProposeBasicAuthPassword implements credentials.Store.
func (c credentials21) ProposeBasicAuthPassword(
	ctx context.Context,
	identity ocpp21j.ChargingStationIdentity,
	messageId string,
	hash ocppsecurity.KeyHash,
) error {
	return proposal(
		c.changes.proposeKey(ctx, identity.Value(), messageId, hash),
		session21.ErrOffline, credentials.ErrInvalidValue,
	)
}

// ProposeSecurityProfile implements credentials.Store.
func (c credentials21) ProposeSecurityProfile(
	ctx context.Context,
	identity ocpp21j.ChargingStationIdentity,
	messageId string,
	profile ocppsecurity.Profile,
) error {
	return proposal(
		c.changes.raiseProfile(ctx, identity.Value(), messageId, profile),
		session21.ErrOffline, credentials.ErrInvalidValue,
	)
}

// Accept implements credentials.Store.
func (c credentials21) Accept(
	ctx context.Context,
	identity ocpp21j.ChargingStationIdentity,
	messageId string,
) error {
	return c.changes.accept(ctx, identity.Value(), messageId)
}

// Discard implements credentials.Store.
func (c credentials21) Discard(
	ctx context.Context,
	identity ocpp21j.ChargingStationIdentity,
	messageId string,
) error {
	return c.changes.discard(ctx, identity.Value(), messageId)
}
