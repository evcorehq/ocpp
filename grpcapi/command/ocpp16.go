package command

import (
	"encoding/json"

	"github.com/evcorehq/ocpp16/outbound"
	"github.com/evcorehq/ocpp16j"
	"github.com/evcorehq/ocpp16messages/cancelreservation"
	"github.com/evcorehq/ocpp16messages/certificatesigned"
	"github.com/evcorehq/ocpp16messages/changeavailability"
	"github.com/evcorehq/ocpp16messages/changeconfiguration"
	"github.com/evcorehq/ocpp16messages/clearcache"
	"github.com/evcorehq/ocpp16messages/clearchargingprofile"
	"github.com/evcorehq/ocpp16messages/datatransfer"
	"github.com/evcorehq/ocpp16messages/deletecertificate"
	"github.com/evcorehq/ocpp16messages/extendedtriggermessage"
	"github.com/evcorehq/ocpp16messages/getcompositeschedule"
	"github.com/evcorehq/ocpp16messages/getconfiguration"
	"github.com/evcorehq/ocpp16messages/getdiagnostics"
	"github.com/evcorehq/ocpp16messages/getinstalledcertificateids"
	"github.com/evcorehq/ocpp16messages/getlocallistversion"
	"github.com/evcorehq/ocpp16messages/getlog"
	"github.com/evcorehq/ocpp16messages/installcertificate"
	"github.com/evcorehq/ocpp16messages/remotestarttransaction"
	"github.com/evcorehq/ocpp16messages/remotestoptransaction"
	"github.com/evcorehq/ocpp16messages/reservenow"
	"github.com/evcorehq/ocpp16messages/reset"
	"github.com/evcorehq/ocpp16messages/sendlocallist"
	"github.com/evcorehq/ocpp16messages/setchargingprofile"
	"github.com/evcorehq/ocpp16messages/signedupdatefirmware"
	"github.com/evcorehq/ocpp16messages/triggermessage"
	"github.com/evcorehq/ocpp16messages/unlockconnector"
	"github.com/evcorehq/ocpp16messages/updatefirmware"
	pb "github.com/evcorehq/ocppapi/command"
)

// messages16 returns the messages that the Central System sends: those of OCPP
// 1.6, chapter 5, and then those of the Security Whitepaper.
func messages16() map[string]message {
	return byAction(
		on16[cancelreservation.Req](ocpp16j.ActionCancelReservation),
		on16[changeavailability.Req](ocpp16j.ActionChangeAvailability),
		on16[changeconfiguration.Req](ocpp16j.ActionChangeConfiguration),
		on16[clearcache.Req](ocpp16j.ActionClearCache),
		on16[clearchargingprofile.Req](ocpp16j.ActionClearChargingProfile),
		on16[datatransfer.Req](ocpp16j.ActionDataTransfer),
		on16[getcompositeschedule.Req](ocpp16j.ActionGetCompositeSchedule),
		on16[getconfiguration.Req](ocpp16j.ActionGetConfiguration),
		on16[getdiagnostics.Req](ocpp16j.ActionGetDiagnostics),
		on16[getlocallistversion.Req](ocpp16j.ActionGetLocalListVersion),
		on16[remotestarttransaction.Req](ocpp16j.ActionRemoteStartTransaction),
		on16[remotestoptransaction.Req](ocpp16j.ActionRemoteStopTransaction),
		on16[reservenow.Req](ocpp16j.ActionReserveNow),
		on16[reset.Req](ocpp16j.ActionReset),
		on16[sendlocallist.Req](ocpp16j.ActionSendLocalList),
		on16[setchargingprofile.Req](ocpp16j.ActionSetChargingProfile),
		on16[triggermessage.Req](ocpp16j.ActionTriggerMessage),
		on16[unlockconnector.Req](ocpp16j.ActionUnlockConnector),
		on16[updatefirmware.Req](ocpp16j.ActionUpdateFirmware),

		on16[certificatesigned.Req](ocpp16j.ActionCertificateSigned),
		on16[deletecertificate.Req](ocpp16j.ActionDeleteCertificate),
		on16[extendedtriggermessage.Req](ocpp16j.ActionExtendedTriggerMessage),
		on16[getinstalledcertificateids.Req](
			ocpp16j.ActionGetInstalledCertificateIds,
		),
		on16[getlog.Req](ocpp16j.ActionGetLog),
		on16[installcertificate.Req](ocpp16j.ActionInstallCertificate),
		on16[signedupdatefirmware.Req](ocpp16j.ActionSignedUpdateFirmware),
	)
}

// on16 returns the message with the Action. R is its request.
func on16[R outbound.Request](action ocpp16j.Action) message {
	return message{
		action: action.String(),
		frame: func(uid string, payload json.RawMessage) ([]byte, error) {
			request, err := ocpp16j.DecodePayload[R](payload)
			if err != nil {
				return nil, err
			}

			uniqueID, err := ocpp16j.NewUniqueId(uid)
			if err != nil {
				return nil, err
			}

			call, err := outbound.NewCall(uniqueID, request)
			if err != nil {
				return nil, err
			}

			return encode(call)
		},
		check: func(_, response json.RawMessage) error {
			_, err := outbound.DecodeConf(action, response)

			return err
		},
	}
}

// answer16 reads the frame that answers a CALL (OCPP-J 1.6, section 4.2).
func answer16(frame []byte) (json.RawMessage, *pb.CallError, error) {
	parsed, err := ocpp16j.Parse(frame)
	if err != nil {
		return nil, nil, err
	}

	switch parsed := parsed.(type) {
	case ocpp16j.CallResult:
		return parsed.Payload(), nil, nil
	case ocpp16j.CallError:
		return nil, &pb.CallError{
			ErrorCode:        string(parsed.ErrorCode()),
			ErrorDescription: parsed.ErrorDescription(),
			ErrorDetails:     string(parsed.ErrorDetails()),
		}, nil
	default:
		return nil, nil, errNotAnswer
	}
}
