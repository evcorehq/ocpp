package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/evcorehq/ocpp/link"
	"github.com/evcorehq/ocpp/registry"
	"github.com/evcorehq/ocpp/session201"
	"github.com/evcorehq/ocpp201j"
	"github.com/evcorehq/ocpp201messages/bootnotification"
	"github.com/evcorehq/ocppsecurity"
)

// bootNotification is the Action whose payload holds the serial number of the
// Charging Station.
const bootNotification ocpp201j.Action = "BootNotification"

// errOtherSerialNumber reports a BootNotificationRequest whose serialNumber
// is not the one in the certificate of the Charging Station. The link server
// closes the connection.
var errOtherSerialNumber = fmt.Errorf(
	"%w: serialNumber is not the commonName of the certificate (B01.FR.12)",
	link.ErrRefused,
)

// checkingSerialNumber returns a HandleFunc that checks the serialNumber of
// each BootNotificationRequest in security profile 3 (B01.FR.11). It answers
// SecurityError to a wrong one, and closes the connection (B01.FR.12). Every
// other CALL goes to next.
func checkingSerialNumber(
	stations registry.Store,
	next session201.HandleFunc,
) session201.HandleFunc {
	return func(
		ctx context.Context,
		identity ocpp201j.ChargingStationIdentity,
		call ocpp201j.Call,
		receivedAt time.Time,
	) (ocpp201j.Message, error) {
		err := checkSerialNumber(ctx, stations, identity, call)
		if errors.Is(err, errOtherSerialNumber) {
			return refuseSerialNumber(call.MessageId())
		}

		if err != nil {
			return nil, err
		}

		return next(ctx, identity, call, receivedAt)
	}
}

// checkSerialNumber returns errOtherSerialNumber when call holds a
// serialNumber that is not the one of the certificate. The certificate
// matched the subject in the registry when the station connected, so the
// subject tells its commonName. The field is optional, and an absent one is
// not wrong.
func checkSerialNumber(
	ctx context.Context,
	stations registry.Store,
	identity ocpp201j.ChargingStationIdentity,
	call ocpp201j.Call,
) error {
	if call.Action() != bootNotification {
		return nil
	}

	station, err := stations.Station(ctx, identity.Value())
	if err != nil {
		return fmt.Errorf("serial number: %w", err)
	}

	if station.SecurityProfile != ocppsecurity.ProfileTLSClientCertificate {
		return nil
	}

	request, err := ocpp201j.DecodeRequest[bootnotification.Request](
		call.Payload(),
	)
	if err != nil {
		return nil //nolint:nilerr // The dispatcher answers a bad payload.
	}

	serialNumber := request.ChargingStation().SerialNumber()
	if serialNumber != nil &&
		serialNumber.Value() != station.CertificateSubject.SerialNumber {
		return errOtherSerialNumber
	}

	return nil
}

// refuseSerialNumber returns the CALLERROR for a wrong serialNumber, with the
// error that closes the connection.
//
//nolint:ireturn // A HandleFunc returns a Message.
func refuseSerialNumber(
	messageID ocpp201j.MessageId,
) (ocpp201j.Message, error) {
	reply, err := ocpp201j.NewCallError(
		messageID,
		ocpp201j.ErrorCodeSecurityError,
		"The serialNumber is not the one of the certificate",
		json.RawMessage(`{}`),
	)
	if err != nil {
		return nil, fmt.Errorf("serial number: %w", err)
	}

	return reply, errOtherSerialNumber
}
