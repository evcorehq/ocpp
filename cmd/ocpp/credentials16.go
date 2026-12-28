package main

import (
	"context"

	"github.com/evcorehq/ocpp/session16"
	"github.com/evcorehq/ocpp16/chargepoint"
	"github.com/evcorehq/ocpp16/credentials"
	"github.com/evcorehq/ocppsecurity"
)

// credentials16 keeps the password and profile changes of OCPP 1.6 in the
// station registry.
type credentials16 struct {
	changes credentialChanges
}

var _ credentials.Store = credentials16{
	changes: credentialChanges{stations: nil},
}

// ProposeAuthorizationKey implements credentials.Store.
func (c credentials16) ProposeAuthorizationKey(
	ctx context.Context,
	identity chargepoint.Identity,
	messageId string,
	hash ocppsecurity.KeyHash,
) error {
	return proposal(
		c.changes.proposeKey(ctx, string(identity), messageId, hash),
		session16.ErrOffline, credentials.ErrInvalidValue,
	)
}

// ProposeSecurityProfile implements credentials.Store.
func (c credentials16) ProposeSecurityProfile(
	ctx context.Context,
	identity chargepoint.Identity,
	messageId string,
	profile ocppsecurity.Profile,
) error {
	return proposal(
		c.changes.proposeProfile(ctx, string(identity), messageId, profile),
		session16.ErrOffline, credentials.ErrInvalidValue,
	)
}

// Accept implements credentials.Store.
func (c credentials16) Accept(
	ctx context.Context,
	identity chargepoint.Identity,
	messageId string,
) error {
	return c.changes.accept(ctx, string(identity), messageId)
}

// Discard implements credentials.Store.
func (c credentials16) Discard(
	ctx context.Context,
	identity chargepoint.Identity,
	messageId string,
) error {
	return c.changes.discard(ctx, string(identity), messageId)
}
