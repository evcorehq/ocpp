package main

import (
	"context"

	"github.com/evcorehq/ocpp/session201"
	"github.com/evcorehq/ocpp201/credentials"
	"github.com/evcorehq/ocpp201j"
	"github.com/evcorehq/ocppsecurity"
)

// credentials201 keeps the password and profile changes of OCPP 2.0.1 in the
// station registry.
type credentials201 struct {
	changes credentialChanges
}

var _ credentials.Store = credentials201{
	changes: credentialChanges{stations: nil},
}

// ProposeBasicAuthPassword implements credentials.Store.
func (c credentials201) ProposeBasicAuthPassword(
	ctx context.Context,
	identity ocpp201j.ChargingStationIdentity,
	messageId string,
	hash ocppsecurity.KeyHash,
) error {
	return proposal(
		c.changes.proposeKey(ctx, identity.Value(), messageId, hash),
		session201.ErrOffline, credentials.ErrInvalidValue,
	)
}

// ProposeSecurityProfile implements credentials.Store.
func (c credentials201) ProposeSecurityProfile(
	ctx context.Context,
	identity ocpp201j.ChargingStationIdentity,
	messageId string,
	profile ocppsecurity.Profile,
) error {
	return proposal(
		c.changes.raiseProfile(ctx, identity.Value(), messageId, profile),
		session201.ErrOffline, credentials.ErrInvalidValue,
	)
}

// Accept implements credentials.Store.
func (c credentials201) Accept(
	ctx context.Context,
	identity ocpp201j.ChargingStationIdentity,
	messageId string,
) error {
	return c.changes.accept(ctx, identity.Value(), messageId)
}

// Discard implements credentials.Store.
func (c credentials201) Discard(
	ctx context.Context,
	identity ocpp201j.ChargingStationIdentity,
	messageId string,
) error {
	return c.changes.discard(ctx, identity.Value(), messageId)
}
