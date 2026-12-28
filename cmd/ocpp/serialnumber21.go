package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/evcorehq/ocpp/registry"
	"github.com/evcorehq/ocpp/session21"
	"github.com/evcorehq/ocpp21j"
	"github.com/evcorehq/ocpp21messages/bootnotification"
	"github.com/evcorehq/ocppsecurity"
)

// bootNotification21 is the Action whose payload holds the serial number of the
// Charging Station.
const bootNotification21 ocpp21j.Action = "BootNotification"

// checkingSerialNumber21 returns a HandleFunc that checks the serialNumber of
// each BootNotificationRequest in security profile 3 (B01.FR.11). It answers
// SecurityError to a wrong one, and closes the connection (B01.FR.12). Every
// other CALL goes to next.
func checkingSerialNumber21(
	stations registry.Store,
	next session21.HandleFunc,
) session21.HandleFunc {
	return func(
		ctx context.Context,
		identity ocpp21j.ChargingStationIdentity,
		call ocpp21j.Call,
		receivedAt time.Time,
	) (ocpp21j.Message, error) {
		err := checkSerialNumber21(ctx, stations, identity, call)
		if errors.Is(err, errOtherSerialNumber) {
			return refuseSerialNumber21(call.MessageId())
		}

		if err != nil {
			return nil, err
		}

		return next(ctx, identity, call, receivedAt)
	}
}

// checkSerialNumber21 returns errOtherSerialNumber when call holds a
// serialNumber that is not the one of the certificate. The certificate
// matched the subject in the registry when the station connected, so the
// subject tells its commonName. The field is optional, and an absent one is
// not wrong.
func checkSerialNumber21(
	ctx context.Context,
	stations registry.Store,
	identity ocpp21j.ChargingStationIdentity,
	call ocpp21j.Call,
) error {
	if call.Action() != bootNotification21 {
		return nil
	}

	station, err := stations.Station(ctx, identity.Value())
	if err != nil {
		return fmt.Errorf("serial number: %w", err)
	}

	if station.SecurityProfile != ocppsecurity.ProfileTLSClientCertificate {
		return nil
	}

	request, err := ocpp21j.DecodeRequest[bootnotification.Request](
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

// refuseSerialNumber21 returns the CALLERROR for a wrong serialNumber, with the
// error that closes the connection.
//
//nolint:ireturn // A HandleFunc returns a Message.
func refuseSerialNumber21(
	messageID ocpp21j.MessageId,
) (ocpp21j.Message, error) {
	reply, err := ocpp21j.NewCallError(
		messageID,
		ocpp21j.ErrorCodeSecurityError,
		"The serialNumber is not the one of the certificate",
		json.RawMessage(`{}`),
	)
	if err != nil {
		return nil, fmt.Errorf("serial number: %w", err)
	}

	return reply, errOtherSerialNumber
}
