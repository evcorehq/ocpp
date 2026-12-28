package main

import (
	"context"
	"time"

	"github.com/evcorehq/ocpp16/chargepoint"
	"github.com/evcorehq/ocpp16/decider"
	"github.com/evcorehq/ocpp16messages/authorize"
	"github.com/evcorehq/ocpp16messages/bootnotification"
	"github.com/evcorehq/ocpp16messages/datatransfer"
	"github.com/evcorehq/ocpp16messages/signcertificate"
	"github.com/evcorehq/ocpp16messages/starttransaction"
	"github.com/evcorehq/ocpp16messages/stoptransaction"
	types "github.com/evcorehq/ocpp16types"
)

// heartbeatInterval is the time between two Heartbeats, in seconds.
const heartbeatInterval = 300

// business gives the business answers of the Central System. This one accepts
// each Charge Point and each idTag. Put your own rules here.
type business struct{}

var _ decider.Decider = business{}

// BootNotification accepts the Charge Point (OCPP 1.6 section 4.2).
func (business) BootNotification(
	context.Context, chargepoint.Identity, bootnotification.Req,
) (bootnotification.Conf, error) {
	now, err := types.NewDateTime(time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		return bootnotification.Conf{}, err
	}

	interval, err := types.NewInteger(heartbeatInterval)
	if err != nil {
		return bootnotification.Conf{}, err
	}

	return bootnotification.NewConf(bootnotification.ConfFields{
		CurrentTime: now,
		Interval:    interval,
		Status:      types.RegistrationStatusAccepted,
	})
}

// Authorize accepts the idTag (section 4.1).
func (business) Authorize(
	context.Context, chargepoint.Identity, authorize.Req,
) (authorize.Conf, error) {
	info, err := accepted()
	if err != nil {
		return authorize.Conf{}, err
	}

	return authorize.NewConf(authorize.ConfFields{IdTagInfo: info})
}

// StartTransaction accepts the idTag (section 4.8). The engine gives the
// transactionId.
func (business) StartTransaction(
	context.Context, chargepoint.Identity, starttransaction.Req,
) (types.IdTagInfo, error) {
	return accepted()
}

// StopTransaction accepts the idTag (section 4.10). A real Central System
// starts its billing here.
func (business) StopTransaction(
	context.Context, chargepoint.Identity, stoptransaction.Req,
) (types.IdTagInfo, error) {
	return accepted()
}

// DataTransfer knows no vendor (section 4.3).
func (business) DataTransfer(
	context.Context, chargepoint.Identity, datatransfer.Req,
) (datatransfer.Conf, error) {
	return datatransfer.NewConf(datatransfer.ConfFields{
		Status: types.DataTransferStatusUnknownVendorId,
		Data:   nil,
	})
}

// SignCertificate signs no certificate (Security Whitepaper, use case A02).
func (business) SignCertificate(
	context.Context, chargepoint.Identity, signcertificate.Req,
) (signcertificate.Conf, error) {
	return signcertificate.NewConf(signcertificate.ConfFields{
		Status: types.GenericStatusEnumTypeRejected,
	})
}

func accepted() (types.IdTagInfo, error) {
	return types.NewIdTagInfo(types.IdTagInfoFields{
		Status:      types.AuthorizationStatusAccepted,
		ExpiryDate:  nil,
		ParentIdTag: nil,
	})
}
