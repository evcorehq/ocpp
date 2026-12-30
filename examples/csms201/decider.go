package main

import (
	"context"
	"time"

	"github.com/evcorehq/ocpp201/decider"
	"github.com/evcorehq/ocpp201j"
	"github.com/evcorehq/ocpp201messages/authorize"
	"github.com/evcorehq/ocpp201messages/bootnotification"
	"github.com/evcorehq/ocpp201messages/datatransfer"
	"github.com/evcorehq/ocpp201messages/get15118evcertificate"
	"github.com/evcorehq/ocpp201messages/getcertificatestatus"
	"github.com/evcorehq/ocpp201messages/notifyevchargingneeds"
	"github.com/evcorehq/ocpp201messages/notifyevchargingschedule"
	"github.com/evcorehq/ocpp201messages/signcertificate"
	"github.com/evcorehq/ocpp201messages/transactionevent"
	types "github.com/evcorehq/ocpp201types"
)

// heartbeatInterval is the time between two Heartbeats, in seconds.
const heartbeatInterval = 300

// business gives the business answers of the CSMS. This one accepts each
// Charging Station, and each IdToken that comes without a contract
// certificate. Put your own rules here.
type business struct{}

var _ decider.Decider = business{}

// BootNotification accepts the Charging Station (use case B01).
func (business) BootNotification(
	context.Context, ocpp201j.ChargingStationIdentity, bootnotification.Request,
) (bootnotification.Response, error) {
	now, err := types.NewDateTime(time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		return bootnotification.Response{}, err
	}

	interval, err := types.NewInteger(heartbeatInterval)
	if err != nil {
		return bootnotification.Response{}, err
	}

	//nolint:exhaustruct_v5 // The other fields are optional.
	return bootnotification.NewResponse(bootnotification.ResponseFields{
		CurrentTime: now,
		Interval:    interval,
		Status:      types.RegistrationStatusEnumTypeAccepted,
	})
}

// Authorize accepts the IdToken (functional block C). This CSMS cannot verify
// a contract certificate of Plug and Charge, so it refuses one with
// CertChainError and Invalid (C07.FR.17).
func (business) Authorize(
	_ context.Context,
	_ ocpp201j.ChargingStationIdentity,
	request authorize.Request,
) (authorize.Response, error) {
	if request.Certificate() != nil ||
		request.Iso15118CertificateHashData() != nil {
		return refuseCertificate()
	}

	info, err := idTokenInfo(types.AuthorizationStatusEnumTypeAccepted)
	if err != nil {
		return authorize.Response{}, err
	}

	//nolint:exhaustruct_v5 // The other fields are optional.
	return authorize.NewResponse(authorize.ResponseFields{IdTokenInfo: info})
}

func refuseCertificate() (authorize.Response, error) {
	info, err := idTokenInfo(types.AuthorizationStatusEnumTypeInvalid)
	if err != nil {
		return authorize.Response{}, err
	}

	status := types.AuthorizeCertificateStatusEnumTypeCertChainError

	//nolint:exhaustruct_v5 // The other fields are optional.
	return authorize.NewResponse(authorize.ResponseFields{
		IdTokenInfo: info, CertificateStatus: &status,
	})
}

// TransactionEvent accepts the idToken of the message, if it has one
// (functional block E). A real CSMS starts its billing on the event Ended.
func (business) TransactionEvent(
	_ context.Context,
	_ ocpp201j.ChargingStationIdentity,
	request transactionevent.Request,
) (transactionevent.Response, error) {
	if request.IdToken() == nil {
		//nolint:exhaustruct_v5 // Every field is optional.
		return transactionevent.NewResponse(transactionevent.ResponseFields{})
	}

	info, err := idTokenInfo(types.AuthorizationStatusEnumTypeAccepted)
	if err != nil {
		return transactionevent.Response{}, err
	}

	//nolint:exhaustruct_v5 // The other fields are optional.
	return transactionevent.NewResponse(
		transactionevent.ResponseFields{IdTokenInfo: &info},
	)
}

// DataTransfer knows no vendor (use case P02).
func (business) DataTransfer(
	context.Context, ocpp201j.ChargingStationIdentity, datatransfer.Request,
) (datatransfer.Response, error) {
	//nolint:exhaustruct_v5 // The other fields are optional.
	return datatransfer.NewResponse(datatransfer.ResponseFields{
		Status: types.DataTransferStatusEnumTypeUnknownVendorId,
	})
}

// SignCertificate signs no certificate (use cases A02 and A03).
func (business) SignCertificate(
	context.Context, ocpp201j.ChargingStationIdentity, signcertificate.Request,
) (signcertificate.Response, error) {
	//nolint:exhaustruct_v5 // The other fields are optional.
	return signcertificate.NewResponse(signcertificate.ResponseFields{
		Status: types.GenericStatusEnumTypeRejected,
	})
}

// Get15118EVCertificate has no contract certificate for the EV (use cases M01
// and M02).
func (business) Get15118EVCertificate(
	context.Context, ocpp201j.ChargingStationIdentity,
	get15118evcertificate.Request,
) (get15118evcertificate.Response, error) {
	//nolint:exhaustruct_v5 // The exiResponse is empty.
	return get15118evcertificate.NewResponse(
		get15118evcertificate.ResponseFields{
			Status: types.Iso15118EVCertificateStatusEnumTypeFailed,
		},
	)
}

// GetCertificateStatus asks no OCSP responder (use case M06).
func (business) GetCertificateStatus(
	context.Context, ocpp201j.ChargingStationIdentity,
	getcertificatestatus.Request,
) (getcertificatestatus.Response, error) {
	//nolint:exhaustruct_v5 // The other fields are optional.
	return getcertificatestatus.NewResponse(
		getcertificatestatus.ResponseFields{
			Status: types.GetCertificateStatusEnumTypeFailed,
		},
	)
}

// NotifyEVChargingNeeds sends no charging profile for the EV (K15.FR.04).
func (business) NotifyEVChargingNeeds(
	context.Context, ocpp201j.ChargingStationIdentity,
	notifyevchargingneeds.Request,
) (notifyevchargingneeds.Response, error) {
	//nolint:exhaustruct_v5 // The other fields are optional.
	return notifyevchargingneeds.NewResponse(
		notifyevchargingneeds.ResponseFields{
			Status: types.NotifyEVChargingNeedsStatusEnumTypeRejected,
		},
	)
}

// NotifyEVChargingSchedule accepts the schedule of the EV, because this CSMS
// sets no limits (use cases K15 to K17).
func (business) NotifyEVChargingSchedule(
	context.Context, ocpp201j.ChargingStationIdentity,
	notifyevchargingschedule.Request,
) (notifyevchargingschedule.Response, error) {
	//nolint:exhaustruct_v5 // The other fields are optional.
	return notifyevchargingschedule.NewResponse(
		notifyevchargingschedule.ResponseFields{
			Status: types.GenericStatusEnumTypeAccepted,
		},
	)
}

func idTokenInfo(
	status types.AuthorizationStatusEnumType,
) (types.IdTokenInfoType, error) {
	//nolint:exhaustruct_v5 // The other fields are optional.
	return types.NewIdTokenInfoType(
		types.IdTokenInfoTypeFields{Status: status},
	)
}
