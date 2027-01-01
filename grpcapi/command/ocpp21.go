package command

import (
	"encoding/json"

	"github.com/evcorehq/ocpp21/dispatch"
	"github.com/evcorehq/ocpp21j"
	"github.com/evcorehq/ocpp21messages/adjustperiodiceventstream"
	"github.com/evcorehq/ocpp21messages/afrrsignal"
	"github.com/evcorehq/ocpp21messages/cancelreservation"
	"github.com/evcorehq/ocpp21messages/certificatesigned"
	"github.com/evcorehq/ocpp21messages/changeavailability"
	"github.com/evcorehq/ocpp21messages/changetransactiontariff"
	"github.com/evcorehq/ocpp21messages/clearcache"
	"github.com/evcorehq/ocpp21messages/clearchargingprofile"
	"github.com/evcorehq/ocpp21messages/cleardercontrol"
	"github.com/evcorehq/ocpp21messages/cleardisplaymessage"
	"github.com/evcorehq/ocpp21messages/cleartariffs"
	"github.com/evcorehq/ocpp21messages/clearvariablemonitoring"
	"github.com/evcorehq/ocpp21messages/costupdated"
	"github.com/evcorehq/ocpp21messages/customerinformation"
	"github.com/evcorehq/ocpp21messages/datatransfer"
	"github.com/evcorehq/ocpp21messages/deletecertificate"
	"github.com/evcorehq/ocpp21messages/getbasereport"
	"github.com/evcorehq/ocpp21messages/getchargingprofiles"
	"github.com/evcorehq/ocpp21messages/getcompositeschedule"
	"github.com/evcorehq/ocpp21messages/getdercontrol"
	"github.com/evcorehq/ocpp21messages/getdisplaymessages"
	"github.com/evcorehq/ocpp21messages/getinstalledcertificateids"
	"github.com/evcorehq/ocpp21messages/getlocallistversion"
	"github.com/evcorehq/ocpp21messages/getlog"
	"github.com/evcorehq/ocpp21messages/getmonitoringreport"
	"github.com/evcorehq/ocpp21messages/getperiodiceventstream"
	"github.com/evcorehq/ocpp21messages/getreport"
	"github.com/evcorehq/ocpp21messages/gettariffs"
	"github.com/evcorehq/ocpp21messages/gettransactionstatus"
	"github.com/evcorehq/ocpp21messages/getvariables"
	"github.com/evcorehq/ocpp21messages/installcertificate"
	"github.com/evcorehq/ocpp21messages/notifyallowedenergytransfer"
	"github.com/evcorehq/ocpp21messages/notifywebpaymentstarted"
	"github.com/evcorehq/ocpp21messages/publishfirmware"
	"github.com/evcorehq/ocpp21messages/requestbatteryswap"
	"github.com/evcorehq/ocpp21messages/requeststarttransaction"
	"github.com/evcorehq/ocpp21messages/requeststoptransaction"
	"github.com/evcorehq/ocpp21messages/reservenow"
	"github.com/evcorehq/ocpp21messages/reset"
	"github.com/evcorehq/ocpp21messages/sendlocallist"
	"github.com/evcorehq/ocpp21messages/setchargingprofile"
	"github.com/evcorehq/ocpp21messages/setdefaulttariff"
	"github.com/evcorehq/ocpp21messages/setdercontrol"
	"github.com/evcorehq/ocpp21messages/setdisplaymessage"
	"github.com/evcorehq/ocpp21messages/setmonitoringbase"
	"github.com/evcorehq/ocpp21messages/setmonitoringlevel"
	"github.com/evcorehq/ocpp21messages/setnetworkprofile"
	"github.com/evcorehq/ocpp21messages/setvariablemonitoring"
	"github.com/evcorehq/ocpp21messages/setvariables"
	"github.com/evcorehq/ocpp21messages/triggermessage"
	"github.com/evcorehq/ocpp21messages/unlockconnector"
	"github.com/evcorehq/ocpp21messages/unpublishfirmware"
	"github.com/evcorehq/ocpp21messages/updatedynamicschedule"
	"github.com/evcorehq/ocpp21messages/updatefirmware"
	"github.com/evcorehq/ocpp21messages/useprioritycharging"
	pb "github.com/evcorehq/ocppapi/command"
)

// messages21 returns the messages of OCPP 2.1 that the CSMS sends
// (Part 2, Messages, section 1).
//
//nolint:funlen,revive // one entry for each message
func messages21() map[string]message {
	return byAction(
		on21[afrrsignal.Request, afrrsignal.Response](ocpp21j.ActionAFRRSignal),
		on21[
			adjustperiodiceventstream.Request,
			adjustperiodiceventstream.Response,
		](ocpp21j.ActionAdjustPeriodicEventStream),
		on21[cancelreservation.Request, cancelreservation.Response](
			ocpp21j.ActionCancelReservation,
		),
		on21[certificatesigned.Request, certificatesigned.Response](
			ocpp21j.ActionCertificateSigned,
		),
		on21[changeavailability.Request, changeavailability.Response](
			ocpp21j.ActionChangeAvailability,
		),
		on21[changetransactiontariff.Request, changetransactiontariff.Response](
			ocpp21j.ActionChangeTransactionTariff,
		),
		on21[clearcache.Request, clearcache.Response](ocpp21j.ActionClearCache),
		on21[clearchargingprofile.Request, clearchargingprofile.Response](
			ocpp21j.ActionClearChargingProfile,
		),
		on21[cleardercontrol.Request, cleardercontrol.Response](
			ocpp21j.ActionClearDERControl,
		),
		on21[cleardisplaymessage.Request, cleardisplaymessage.Response](
			ocpp21j.ActionClearDisplayMessage,
		),
		on21[cleartariffs.Request, cleartariffs.Response](
			ocpp21j.ActionClearTariffs,
		),
		on21[clearvariablemonitoring.Request, clearvariablemonitoring.Response](
			ocpp21j.ActionClearVariableMonitoring,
		),
		on21[costupdated.Request, costupdated.Response](
			ocpp21j.ActionCostUpdated,
		),
		on21[customerinformation.Request, customerinformation.Response](
			ocpp21j.ActionCustomerInformation,
		),
		on21[datatransfer.Request, datatransfer.Response](
			ocpp21j.ActionDataTransfer,
		),
		on21[deletecertificate.Request, deletecertificate.Response](
			ocpp21j.ActionDeleteCertificate,
		),
		on21[getbasereport.Request, getbasereport.Response](
			ocpp21j.ActionGetBaseReport,
		),
		on21[getchargingprofiles.Request, getchargingprofiles.Response](
			ocpp21j.ActionGetChargingProfiles,
		),
		on21[getcompositeschedule.Request, getcompositeschedule.Response](
			ocpp21j.ActionGetCompositeSchedule,
		),
		on21[getdercontrol.Request, getdercontrol.Response](
			ocpp21j.ActionGetDERControl,
		),
		on21[getdisplaymessages.Request, getdisplaymessages.Response](
			ocpp21j.ActionGetDisplayMessages,
		),
		on21[
			getinstalledcertificateids.Request,
			getinstalledcertificateids.Response,
		](ocpp21j.ActionGetInstalledCertificateIds),
		on21[getlocallistversion.Request, getlocallistversion.Response](
			ocpp21j.ActionGetLocalListVersion,
		),
		on21[getlog.Request, getlog.Response](ocpp21j.ActionGetLog),
		on21[getmonitoringreport.Request, getmonitoringreport.Response](
			ocpp21j.ActionGetMonitoringReport,
		),
		on21[getperiodiceventstream.Request, getperiodiceventstream.Response](
			ocpp21j.ActionGetPeriodicEventStream,
		),
		on21[getreport.Request, getreport.Response](ocpp21j.ActionGetReport),
		on21[gettariffs.Request, gettariffs.Response](ocpp21j.ActionGetTariffs),
		on21[gettransactionstatus.Request, gettransactionstatus.Response](
			ocpp21j.ActionGetTransactionStatus,
		),
		on21[getvariables.Request, getvariables.Response](
			ocpp21j.ActionGetVariables,
		),
		on21[installcertificate.Request, installcertificate.Response](
			ocpp21j.ActionInstallCertificate,
		),
		on21[
			notifyallowedenergytransfer.Request,
			notifyallowedenergytransfer.Response,
		](ocpp21j.ActionNotifyAllowedEnergyTransfer),
		on21[
			notifywebpaymentstarted.Request,
			notifywebpaymentstarted.Response,
		](ocpp21j.ActionNotifyWebPaymentStarted),
		on21[publishfirmware.Request, publishfirmware.Response](
			ocpp21j.ActionPublishFirmware,
		),
		on21[requestbatteryswap.Request, requestbatteryswap.Response](
			ocpp21j.ActionRequestBatterySwap,
		),
		on21[requeststarttransaction.Request, requeststarttransaction.Response](
			ocpp21j.ActionRequestStartTransaction,
		),
		on21[requeststoptransaction.Request, requeststoptransaction.Response](
			ocpp21j.ActionRequestStopTransaction,
		),
		on21[reservenow.Request, reservenow.Response](ocpp21j.ActionReserveNow),
		on21[reset.Request, reset.Response](ocpp21j.ActionReset),
		on21[sendlocallist.Request, sendlocallist.Response](
			ocpp21j.ActionSendLocalList,
		),
		on21[setchargingprofile.Request, setchargingprofile.Response](
			ocpp21j.ActionSetChargingProfile,
		),
		on21[setdercontrol.Request, setdercontrol.Response](
			ocpp21j.ActionSetDERControl,
		),
		on21[setdefaulttariff.Request, setdefaulttariff.Response](
			ocpp21j.ActionSetDefaultTariff,
		),
		on21[setdisplaymessage.Request, setdisplaymessage.Response](
			ocpp21j.ActionSetDisplayMessage,
		),
		on21[setmonitoringbase.Request, setmonitoringbase.Response](
			ocpp21j.ActionSetMonitoringBase,
		),
		on21[setmonitoringlevel.Request, setmonitoringlevel.Response](
			ocpp21j.ActionSetMonitoringLevel,
		),
		on21[setnetworkprofile.Request, setnetworkprofile.Response](
			ocpp21j.ActionSetNetworkProfile,
		),
		on21[setvariablemonitoring.Request, setvariablemonitoring.Response](
			ocpp21j.ActionSetVariableMonitoring,
		),
		on21[setvariables.Request, setvariables.Response](
			ocpp21j.ActionSetVariables,
		),
		on21[triggermessage.Request, triggermessage.Response](
			ocpp21j.ActionTriggerMessage,
		),
		on21[unlockconnector.Request, unlockconnector.Response](
			ocpp21j.ActionUnlockConnector,
		),
		on21[unpublishfirmware.Request, unpublishfirmware.Response](
			ocpp21j.ActionUnpublishFirmware,
		),
		on21[updatedynamicschedule.Request, updatedynamicschedule.Response](
			ocpp21j.ActionUpdateDynamicSchedule,
		),
		on21[updatefirmware.Request, updatefirmware.Response](
			ocpp21j.ActionUpdateFirmware,
		),
		on21[useprioritycharging.Request, useprioritycharging.Response](
			ocpp21j.ActionUsePriorityCharging,
		),
	)
}

// on21 returns the message with the Action. Q and R are its request and its
// response.
func on21[Q ocpp21j.RequestPayload, R ocpp21j.ResponsePayload](
	action ocpp21j.Action,
) message {
	return message{
		action: action.String(),
		frame: func(uid string, payload json.RawMessage) ([]byte, error) {
			_, err := ocpp21j.DecodeRequest[Q](payload)
			if err != nil {
				return nil, err
			}

			messageID, err := ocpp21j.NewMessageId(uid)
			if err != nil {
				return nil, err
			}

			call, err := ocpp21j.NewCall(messageID, action, payload)
			if err != nil {
				return nil, err
			}

			return encode(call)
		},
		check: func(request, response json.RawMessage) error {
			return check21[R](action, request, response)
		},
	}
}

// check21 checks a response of the station on its own, and then against the
// request.
func check21[R ocpp21j.ResponsePayload](
	action ocpp21j.Action,
	request, response json.RawMessage,
) error {
	_, err := ocpp21j.DecodeResponse[R](response)
	if err != nil {
		return err
	}

	return dispatch.CheckAnswer(action, request, response)
}

// answer21 reads the frame that answers a CALL (Part 4, section 4.2).
func answer21(frame []byte) (json.RawMessage, *pb.CallError, error) {
	parsed, err := ocpp21j.Parse(frame)
	if err != nil {
		return nil, nil, err
	}

	switch parsed := parsed.(type) {
	case ocpp21j.CallResult:
		return parsed.Payload(), nil, nil
	case ocpp21j.CallError:
		return nil, &pb.CallError{
			ErrorCode:        parsed.ErrorCode().String(),
			ErrorDescription: parsed.ErrorDescription(),
			ErrorDetails:     string(parsed.ErrorDetails()),
		}, nil
	default:
		return nil, nil, errNotAnswer
	}
}
