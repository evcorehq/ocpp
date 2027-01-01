package command

import (
	"encoding/json"

	"github.com/evcorehq/ocpp201/dispatch"
	"github.com/evcorehq/ocpp201j"
	"github.com/evcorehq/ocpp201messages/cancelreservation"
	"github.com/evcorehq/ocpp201messages/certificatesigned"
	"github.com/evcorehq/ocpp201messages/changeavailability"
	"github.com/evcorehq/ocpp201messages/clearcache"
	"github.com/evcorehq/ocpp201messages/clearchargingprofile"
	"github.com/evcorehq/ocpp201messages/cleardisplaymessage"
	"github.com/evcorehq/ocpp201messages/clearvariablemonitoring"
	"github.com/evcorehq/ocpp201messages/costupdated"
	"github.com/evcorehq/ocpp201messages/customerinformation"
	"github.com/evcorehq/ocpp201messages/datatransfer"
	"github.com/evcorehq/ocpp201messages/deletecertificate"
	"github.com/evcorehq/ocpp201messages/getbasereport"
	"github.com/evcorehq/ocpp201messages/getchargingprofiles"
	"github.com/evcorehq/ocpp201messages/getcompositeschedule"
	"github.com/evcorehq/ocpp201messages/getdisplaymessages"
	"github.com/evcorehq/ocpp201messages/getinstalledcertificateids"
	"github.com/evcorehq/ocpp201messages/getlocallistversion"
	"github.com/evcorehq/ocpp201messages/getlog"
	"github.com/evcorehq/ocpp201messages/getmonitoringreport"
	"github.com/evcorehq/ocpp201messages/getreport"
	"github.com/evcorehq/ocpp201messages/gettransactionstatus"
	"github.com/evcorehq/ocpp201messages/getvariables"
	"github.com/evcorehq/ocpp201messages/installcertificate"
	"github.com/evcorehq/ocpp201messages/publishfirmware"
	"github.com/evcorehq/ocpp201messages/requeststarttransaction"
	"github.com/evcorehq/ocpp201messages/requeststoptransaction"
	"github.com/evcorehq/ocpp201messages/reservenow"
	"github.com/evcorehq/ocpp201messages/reset"
	"github.com/evcorehq/ocpp201messages/sendlocallist"
	"github.com/evcorehq/ocpp201messages/setchargingprofile"
	"github.com/evcorehq/ocpp201messages/setdisplaymessage"
	"github.com/evcorehq/ocpp201messages/setmonitoringbase"
	"github.com/evcorehq/ocpp201messages/setmonitoringlevel"
	"github.com/evcorehq/ocpp201messages/setnetworkprofile"
	"github.com/evcorehq/ocpp201messages/setvariablemonitoring"
	"github.com/evcorehq/ocpp201messages/setvariables"
	"github.com/evcorehq/ocpp201messages/triggermessage"
	"github.com/evcorehq/ocpp201messages/unlockconnector"
	"github.com/evcorehq/ocpp201messages/unpublishfirmware"
	"github.com/evcorehq/ocpp201messages/updatefirmware"
	pb "github.com/evcorehq/ocppapi/command"
)

// messages201 returns the messages of OCPP 2.0.1 that the CSMS sends
// (Part 2, Messages, section 1).
//
//nolint:funlen,revive // one entry for each message
func messages201() map[string]message {
	return byAction(
		on201[cancelreservation.Request, cancelreservation.Response](
			ocpp201j.ActionCancelReservation,
		),
		on201[certificatesigned.Request, certificatesigned.Response](
			ocpp201j.ActionCertificateSigned,
		),
		on201[changeavailability.Request, changeavailability.Response](
			ocpp201j.ActionChangeAvailability,
		),
		on201[clearcache.Request, clearcache.Response](
			ocpp201j.ActionClearCache,
		),
		on201[clearchargingprofile.Request, clearchargingprofile.Response](
			ocpp201j.ActionClearChargingProfile,
		),
		on201[cleardisplaymessage.Request, cleardisplaymessage.Response](
			ocpp201j.ActionClearDisplayMessage,
		),
		on201[
			clearvariablemonitoring.Request,
			clearvariablemonitoring.Response,
		](ocpp201j.ActionClearVariableMonitoring),
		on201[costupdated.Request, costupdated.Response](
			ocpp201j.ActionCostUpdated,
		),
		on201[customerinformation.Request, customerinformation.Response](
			ocpp201j.ActionCustomerInformation,
		),
		on201[datatransfer.Request, datatransfer.Response](
			ocpp201j.ActionDataTransfer,
		),
		on201[deletecertificate.Request, deletecertificate.Response](
			ocpp201j.ActionDeleteCertificate,
		),
		on201[getbasereport.Request, getbasereport.Response](
			ocpp201j.ActionGetBaseReport,
		),
		on201[getchargingprofiles.Request, getchargingprofiles.Response](
			ocpp201j.ActionGetChargingProfiles,
		),
		on201[getcompositeschedule.Request, getcompositeschedule.Response](
			ocpp201j.ActionGetCompositeSchedule,
		),
		on201[getdisplaymessages.Request, getdisplaymessages.Response](
			ocpp201j.ActionGetDisplayMessages,
		),
		on201[
			getinstalledcertificateids.Request,
			getinstalledcertificateids.Response,
		](ocpp201j.ActionGetInstalledCertificateIds),
		on201[getlocallistversion.Request, getlocallistversion.Response](
			ocpp201j.ActionGetLocalListVersion,
		),
		on201[getlog.Request, getlog.Response](ocpp201j.ActionGetLog),
		on201[getmonitoringreport.Request, getmonitoringreport.Response](
			ocpp201j.ActionGetMonitoringReport,
		),
		on201[getreport.Request, getreport.Response](ocpp201j.ActionGetReport),
		on201[gettransactionstatus.Request, gettransactionstatus.Response](
			ocpp201j.ActionGetTransactionStatus,
		),
		on201[getvariables.Request, getvariables.Response](
			ocpp201j.ActionGetVariables,
		),
		on201[installcertificate.Request, installcertificate.Response](
			ocpp201j.ActionInstallCertificate,
		),
		on201[publishfirmware.Request, publishfirmware.Response](
			ocpp201j.ActionPublishFirmware,
		),
		on201[
			requeststarttransaction.Request,
			requeststarttransaction.Response,
		](ocpp201j.ActionRequestStartTransaction),
		on201[requeststoptransaction.Request, requeststoptransaction.Response](
			ocpp201j.ActionRequestStopTransaction,
		),
		on201[reservenow.Request, reservenow.Response](
			ocpp201j.ActionReserveNow,
		),
		on201[reset.Request, reset.Response](ocpp201j.ActionReset),
		on201[sendlocallist.Request, sendlocallist.Response](
			ocpp201j.ActionSendLocalList,
		),
		on201[setchargingprofile.Request, setchargingprofile.Response](
			ocpp201j.ActionSetChargingProfile,
		),
		on201[setdisplaymessage.Request, setdisplaymessage.Response](
			ocpp201j.ActionSetDisplayMessage,
		),
		on201[setmonitoringbase.Request, setmonitoringbase.Response](
			ocpp201j.ActionSetMonitoringBase,
		),
		on201[setmonitoringlevel.Request, setmonitoringlevel.Response](
			ocpp201j.ActionSetMonitoringLevel,
		),
		on201[setnetworkprofile.Request, setnetworkprofile.Response](
			ocpp201j.ActionSetNetworkProfile,
		),
		on201[setvariablemonitoring.Request, setvariablemonitoring.Response](
			ocpp201j.ActionSetVariableMonitoring,
		),
		on201[setvariables.Request, setvariables.Response](
			ocpp201j.ActionSetVariables,
		),
		on201[triggermessage.Request, triggermessage.Response](
			ocpp201j.ActionTriggerMessage,
		),
		on201[unlockconnector.Request, unlockconnector.Response](
			ocpp201j.ActionUnlockConnector,
		),
		on201[unpublishfirmware.Request, unpublishfirmware.Response](
			ocpp201j.ActionUnpublishFirmware,
		),
		on201[updatefirmware.Request, updatefirmware.Response](
			ocpp201j.ActionUpdateFirmware,
		),
	)
}

// on201 returns the message with the Action. Q and R are its request and its
// response.
func on201[Q ocpp201j.RequestPayload, R ocpp201j.ResponsePayload](
	action ocpp201j.Action,
) message {
	return message{
		action: action.String(),
		frame: func(uid string, payload json.RawMessage) ([]byte, error) {
			_, err := ocpp201j.DecodeRequest[Q](payload)
			if err != nil {
				return nil, err
			}

			messageID, err := ocpp201j.NewMessageId(uid)
			if err != nil {
				return nil, err
			}

			call, err := ocpp201j.NewCall(messageID, action, payload)
			if err != nil {
				return nil, err
			}

			return encode(call)
		},
		check: func(request, response json.RawMessage) error {
			return check201[R](action, request, response)
		},
	}
}

// check201 checks a response of the station on its own, and then against the
// request.
func check201[R ocpp201j.ResponsePayload](
	action ocpp201j.Action,
	request, response json.RawMessage,
) error {
	_, err := ocpp201j.DecodeResponse[R](response)
	if err != nil {
		return err
	}

	return dispatch.CheckAnswer(action, request, response)
}

// answer201 reads the frame that answers a CALL (Part 4, section 4.2).
func answer201(frame []byte) (json.RawMessage, *pb.CallError, error) {
	parsed, err := ocpp201j.Parse(frame)
	if err != nil {
		return nil, nil, err
	}

	switch parsed := parsed.(type) {
	case ocpp201j.CallResult:
		return parsed.Payload(), nil, nil
	case ocpp201j.CallError:
		return nil, &pb.CallError{
			ErrorCode:        parsed.ErrorCode().String(),
			ErrorDescription: parsed.ErrorDescription(),
			ErrorDetails:     string(parsed.ErrorDetails()),
		}, nil
	default:
		return nil, nil, errNotAnswer
	}
}
