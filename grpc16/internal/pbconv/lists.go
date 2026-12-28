package pbconv

import types "github.com/evcorehq/ocpp16types"

// The spec values of each enumeration, in the spec's order: the order of the
// tables of OCPP 1.6, chapter 7, which the ocppapi enums follow.

// authorizationStatuses lists AuthorizationStatus (section 7.2).
func authorizationStatuses() []types.AuthorizationStatus {
	return []types.AuthorizationStatus{
		types.AuthorizationStatusAccepted,
		types.AuthorizationStatusBlocked,
		types.AuthorizationStatusExpired,
		types.AuthorizationStatusInvalid,
		types.AuthorizationStatusConcurrentTx,
	}
}

// dataTransferStatuses lists DataTransferStatus (section 7.23).
func dataTransferStatuses() []types.DataTransferStatus {
	return []types.DataTransferStatus{
		types.DataTransferStatusAccepted,
		types.DataTransferStatusRejected,
		types.DataTransferStatusUnknownMessageId,
		types.DataTransferStatusUnknownVendorId,
	}
}

// registrationStatuses lists RegistrationStatus (section 7.38).
func registrationStatuses() []types.RegistrationStatus {
	return []types.RegistrationStatus{
		types.RegistrationStatusAccepted,
		types.RegistrationStatusPending,
		types.RegistrationStatusRejected,
	}
}

// reasons lists Reason (section 7.36).
func reasons() []types.Reason {
	return []types.Reason{
		types.ReasonDeAuthorized,
		types.ReasonEmergencyStop,
		types.ReasonEVDisconnected,
		types.ReasonHardReset,
		types.ReasonLocal,
		types.ReasonOther,
		types.ReasonPowerLoss,
		types.ReasonReboot,
		types.ReasonRemote,
		types.ReasonSoftReset,
		types.ReasonUnlockCommand,
	}
}

// readingContexts lists ReadingContext (section 7.35).
func readingContexts() []types.ReadingContext {
	return []types.ReadingContext{
		types.ReadingContextInterruptionBegin,
		types.ReadingContextInterruptionEnd,
		types.ReadingContextOther,
		types.ReadingContextSampleClock,
		types.ReadingContextSamplePeriodic,
		types.ReadingContextTransactionBegin,
		types.ReadingContextTransactionEnd,
		types.ReadingContextTrigger,
	}
}

// valueFormats lists ValueFormat (section 7.49).
func valueFormats() []types.ValueFormat {
	return []types.ValueFormat{
		types.ValueFormatRaw,
		types.ValueFormatSignedData,
	}
}

// measurands lists Measurand (section 7.31).
func measurands() []types.Measurand {
	return []types.Measurand{
		types.MeasurandCurrentExport,
		types.MeasurandCurrentImport,
		types.MeasurandCurrentOffered,
		types.MeasurandEnergyActiveExportRegister,
		types.MeasurandEnergyActiveImportRegister,
		types.MeasurandEnergyReactiveExportRegister,
		types.MeasurandEnergyReactiveImportRegister,
		types.MeasurandEnergyActiveExportInterval,
		types.MeasurandEnergyActiveImportInterval,
		types.MeasurandEnergyReactiveExportInterval,
		types.MeasurandEnergyReactiveImportInterval,
		types.MeasurandFrequency,
		types.MeasurandPowerActiveExport,
		types.MeasurandPowerActiveImport,
		types.MeasurandPowerFactor,
		types.MeasurandPowerOffered,
		types.MeasurandPowerReactiveExport,
		types.MeasurandPowerReactiveImport,
		types.MeasurandRPM,
		types.MeasurandSoC,
		types.MeasurandTemperature,
		types.MeasurandVoltage,
	}
}

// phases lists Phase (section 7.34).
func phases() []types.Phase {
	return []types.Phase{
		types.PhaseL1,
		types.PhaseL2,
		types.PhaseL3,
		types.PhaseN,
		types.PhaseL1N,
		types.PhaseL2N,
		types.PhaseL3N,
		types.PhaseL1L2,
		types.PhaseL2L3,
		types.PhaseL3L1,
	}
}

// locations lists Location (section 7.30).
func locations() []types.Location {
	return []types.Location{
		types.LocationBody,
		types.LocationCable,
		types.LocationEV,
		types.LocationInlet,
		types.LocationOutlet,
	}
}

// unitsOfMeasure lists UnitOfMeasure (section 7.45).
func unitsOfMeasure() []types.UnitOfMeasure {
	return []types.UnitOfMeasure{
		types.UnitOfMeasureWh,
		types.UnitOfMeasureKWh,
		types.UnitOfMeasureVarh,
		types.UnitOfMeasureKvarh,
		types.UnitOfMeasureW,
		types.UnitOfMeasureKW,
		types.UnitOfMeasureVA,
		types.UnitOfMeasureKVA,
		types.UnitOfMeasureVar,
		types.UnitOfMeasureKvar,
		types.UnitOfMeasureA,
		types.UnitOfMeasureV,
		types.UnitOfMeasureCelsius,
		types.UnitOfMeasureFahrenheit,
		types.UnitOfMeasureK,
		types.UnitOfMeasurePercent,
	}
}

// chargingProfilePurposes lists ChargingProfilePurposeType (section 7.10).
func chargingProfilePurposes() []types.ChargingProfilePurposeType {
	return []types.ChargingProfilePurposeType{
		types.ChargingProfilePurposeTypeChargePointMaxProfile,
		types.ChargingProfilePurposeTypeTxDefaultProfile,
		types.ChargingProfilePurposeTypeTxProfile,
	}
}

// chargingProfileKinds lists ChargingProfileKindType (section 7.9).
func chargingProfileKinds() []types.ChargingProfileKindType {
	return []types.ChargingProfileKindType{
		types.ChargingProfileKindTypeAbsolute,
		types.ChargingProfileKindTypeRecurring,
		types.ChargingProfileKindTypeRelative,
	}
}

// recurrencyKinds lists RecurrencyKindType (section 7.37).
func recurrencyKinds() []types.RecurrencyKindType {
	return []types.RecurrencyKindType{
		types.RecurrencyKindTypeDaily,
		types.RecurrencyKindTypeWeekly,
	}
}

// chargingRateUnits lists ChargingRateUnitType (section 7.12).
func chargingRateUnits() []types.ChargingRateUnitType {
	return []types.ChargingRateUnitType{
		types.ChargingRateUnitTypeW,
		types.ChargingRateUnitTypeA,
	}
}

// errorCodes lists ChargePointErrorCode (section 7.6).
func errorCodes() []types.ChargePointErrorCode {
	return []types.ChargePointErrorCode{
		types.ChargePointErrorCodeConnectorLockFailure,
		types.ChargePointErrorCodeEVCommunicationError,
		types.ChargePointErrorCodeGroundFailure,
		types.ChargePointErrorCodeHighTemperature,
		types.ChargePointErrorCodeInternalError,
		types.ChargePointErrorCodeLocalListConflict,
		types.ChargePointErrorCodeNoError,
		types.ChargePointErrorCodeOtherError,
		types.ChargePointErrorCodeOverCurrentFailure,
		types.ChargePointErrorCodeOverVoltage,
		types.ChargePointErrorCodePowerMeterFailure,
		types.ChargePointErrorCodePowerSwitchFailure,
		types.ChargePointErrorCodeReaderFailure,
		types.ChargePointErrorCodeResetFailure,
		types.ChargePointErrorCodeUnderVoltage,
		types.ChargePointErrorCodeWeakSignal,
	}
}

// chargePointStatuses lists ChargePointStatus (section 7.7).
func chargePointStatuses() []types.ChargePointStatus {
	return []types.ChargePointStatus{
		types.ChargePointStatusAvailable,
		types.ChargePointStatusPreparing,
		types.ChargePointStatusCharging,
		types.ChargePointStatusSuspendedEVSE,
		types.ChargePointStatusSuspendedEV,
		types.ChargePointStatusFinishing,
		types.ChargePointStatusReserved,
		types.ChargePointStatusUnavailable,
		types.ChargePointStatusFaulted,
	}
}
