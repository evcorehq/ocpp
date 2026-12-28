package command

import types "github.com/evcorehq/ocpp16types"

// The spec values of each enumeration of the Command API, in the spec's
// order: the order of the ocppapi enums.

// availabilityTypes lists AvailabilityType (OCPP 1.6, section 7.4).
func availabilityTypes() []types.AvailabilityType {
	return []types.AvailabilityType{
		types.AvailabilityTypeInoperative,
		types.AvailabilityTypeOperative,
	}
}

// availabilityStatuses lists AvailabilityStatus (OCPP 1.6, section 7.3).
func availabilityStatuses() []types.AvailabilityStatus {
	return []types.AvailabilityStatus{
		types.AvailabilityStatusAccepted,
		types.AvailabilityStatusRejected,
		types.AvailabilityStatusScheduled,
	}
}

// configurationStatuses lists ConfigurationStatus (OCPP 1.6, section 7.22).
func configurationStatuses() []types.ConfigurationStatus {
	return []types.ConfigurationStatus{
		types.ConfigurationStatusAccepted,
		types.ConfigurationStatusRejected,
		types.ConfigurationStatusRebootRequired,
		types.ConfigurationStatusNotSupported,
	}
}

// clearCacheStatuses lists ClearCacheStatus (OCPP 1.6, section 7.20).
func clearCacheStatuses() []types.ClearCacheStatus {
	return []types.ClearCacheStatus{
		types.ClearCacheStatusAccepted,
		types.ClearCacheStatusRejected,
	}
}

// remoteStartStopStatuses lists RemoteStartStopStatus (OCPP 1.6, section
// 7.39).
func remoteStartStopStatuses() []types.RemoteStartStopStatus {
	return []types.RemoteStartStopStatus{
		types.RemoteStartStopStatusAccepted,
		types.RemoteStartStopStatusRejected,
	}
}

// resetTypes lists ResetType (OCPP 1.6, section 7.42).
func resetTypes() []types.ResetType {
	return []types.ResetType{types.ResetTypeHard, types.ResetTypeSoft}
}

// resetStatuses lists ResetStatus (OCPP 1.6, section 7.41).
func resetStatuses() []types.ResetStatus {
	return []types.ResetStatus{
		types.ResetStatusAccepted,
		types.ResetStatusRejected,
	}
}

// unlockStatuses lists UnlockStatus (OCPP 1.6, section 7.46).
func unlockStatuses() []types.UnlockStatus {
	return []types.UnlockStatus{
		types.UnlockStatusUnlocked,
		types.UnlockStatusUnlockFailed,
		types.UnlockStatusNotSupported,
	}
}

// cancelReservationStatuses lists CancelReservationStatus (OCPP 1.6, section
// 7.5).
func cancelReservationStatuses() []types.CancelReservationStatus {
	return []types.CancelReservationStatus{
		types.CancelReservationStatusAccepted,
		types.CancelReservationStatusRejected,
	}
}

// reservationStatuses lists ReservationStatus (OCPP 1.6, section 7.40).
func reservationStatuses() []types.ReservationStatus {
	return []types.ReservationStatus{
		types.ReservationStatusAccepted,
		types.ReservationStatusFaulted,
		types.ReservationStatusOccupied,
		types.ReservationStatusRejected,
		types.ReservationStatusUnavailable,
	}
}

// updateTypes lists UpdateType (OCPP 1.6, section 7.48).
func updateTypes() []types.UpdateType {
	return []types.UpdateType{
		types.UpdateTypeDifferential,
		types.UpdateTypeFull,
	}
}

// updateStatuses lists UpdateStatus (OCPP 1.6, section 7.47).
func updateStatuses() []types.UpdateStatus {
	return []types.UpdateStatus{
		types.UpdateStatusAccepted,
		types.UpdateStatusFailed,
		types.UpdateStatusNotSupported,
		types.UpdateStatusVersionMismatch,
	}
}

// messageTriggers lists MessageTrigger (OCPP 1.6, section 7.32).
func messageTriggers() []types.MessageTrigger {
	return []types.MessageTrigger{
		types.MessageTriggerBootNotification,
		types.MessageTriggerDiagnosticsStatusNotification,
		types.MessageTriggerFirmwareStatusNotification,
		types.MessageTriggerHeartbeat,
		types.MessageTriggerMeterValues,
		types.MessageTriggerStatusNotification,
	}
}

// triggerMessageStatuses lists TriggerMessageStatus (OCPP 1.6, section 7.44).
func triggerMessageStatuses() []types.TriggerMessageStatus {
	return []types.TriggerMessageStatus{
		types.TriggerMessageStatusAccepted,
		types.TriggerMessageStatusRejected,
		types.TriggerMessageStatusNotImplemented,
	}
}

// clearChargingProfileStatuses lists ClearChargingProfileStatus (OCPP 1.6,
// section 7.21).
func clearChargingProfileStatuses() []types.ClearChargingProfileStatus {
	return []types.ClearChargingProfileStatus{
		types.ClearChargingProfileStatusAccepted,
		types.ClearChargingProfileStatusUnknown,
	}
}

// getCompositeScheduleStatuses lists GetCompositeScheduleStatus (OCPP 1.6,
// section 7.26).
func getCompositeScheduleStatuses() []types.GetCompositeScheduleStatus {
	return []types.GetCompositeScheduleStatus{
		types.GetCompositeScheduleStatusAccepted,
		types.GetCompositeScheduleStatusRejected,
	}
}

// chargingProfileStatuses lists ChargingProfileStatus (OCPP 1.6, section
// 7.11).
func chargingProfileStatuses() []types.ChargingProfileStatus {
	return []types.ChargingProfileStatus{
		types.ChargingProfileStatusAccepted,
		types.ChargingProfileStatusRejected,
		types.ChargingProfileStatusNotSupported,
	}
}
