package events

import types "github.com/evcorehq/ocpp16types"

// The spec values of each enumeration of the Events API, in the spec's
// order: the order of the ocppapi enums.

// diagnosticsStatuses lists DiagnosticsStatus (OCPP 1.6, section 7.24).
func diagnosticsStatuses() []types.DiagnosticsStatus {
	return []types.DiagnosticsStatus{
		types.DiagnosticsStatusIdle,
		types.DiagnosticsStatusUploaded,
		types.DiagnosticsStatusUploadFailed,
		types.DiagnosticsStatusUploading,
	}
}

// firmwareStatuses lists FirmwareStatus (OCPP 1.6, section 7.25).
func firmwareStatuses() []types.FirmwareStatus {
	return []types.FirmwareStatus{
		types.FirmwareStatusDownloaded,
		types.FirmwareStatusDownloadFailed,
		types.FirmwareStatusDownloading,
		types.FirmwareStatusIdle,
		types.FirmwareStatusInstallationFailed,
		types.FirmwareStatusInstalling,
		types.FirmwareStatusInstalled,
	}
}

// uploadLogStatuses lists UploadLogStatusEnumType
// (OCPP 1.6 Security Whitepaper, section 6.19).
func uploadLogStatuses() []types.UploadLogStatusEnumType {
	return []types.UploadLogStatusEnumType{
		types.UploadLogStatusEnumTypeBadMessage,
		types.UploadLogStatusEnumTypeIdle,
		types.UploadLogStatusEnumTypeNotSupportedOperation,
		types.UploadLogStatusEnumTypePermissionDenied,
		types.UploadLogStatusEnumTypeUploaded,
		types.UploadLogStatusEnumTypeUploadFailure,
		types.UploadLogStatusEnumTypeUploading,
	}
}

// signedFirmwareStatuses lists FirmwareStatusEnumType
// (OCPP 1.6 Security Whitepaper, section 6.8).
func signedFirmwareStatuses() []types.FirmwareStatusEnumType {
	return []types.FirmwareStatusEnumType{
		types.FirmwareStatusEnumTypeDownloaded,
		types.FirmwareStatusEnumTypeDownloadFailed,
		types.FirmwareStatusEnumTypeDownloading,
		types.FirmwareStatusEnumTypeDownloadScheduled,
		types.FirmwareStatusEnumTypeDownloadPaused,
		types.FirmwareStatusEnumTypeIdle,
		types.FirmwareStatusEnumTypeInstallationFailed,
		types.FirmwareStatusEnumTypeInstalling,
		types.FirmwareStatusEnumTypeInstalled,
		types.FirmwareStatusEnumTypeInstallRebooting,
		types.FirmwareStatusEnumTypeInstallScheduled,
		types.FirmwareStatusEnumTypeInstallVerificationFailed,
		types.FirmwareStatusEnumTypeInvalidSignature,
		types.FirmwareStatusEnumTypeSignatureVerified,
	}
}
