package command

import types "github.com/evcorehq/ocpp16types"

type installedCertificateStatus = types.GetInstalledCertificateStatusEnumType

// The spec values of each enumeration of the OCPP 1.6 Security Whitepaper, in
// the spec's order: the order of the ocppapi enums.

// certificateSignedStatuses lists CertificateSignedStatusEnumType
// (OCPP 1.6 Security Whitepaper, section 6.2).
func certificateSignedStatuses() []types.CertificateSignedStatusEnumType {
	return []types.CertificateSignedStatusEnumType{
		types.CertificateSignedStatusEnumTypeAccepted,
		types.CertificateSignedStatusEnumTypeRejected,
	}
}

// extendedMessageTriggers lists MessageTriggerEnumType
// (OCPP 1.6 Security Whitepaper, section 6.16).
func extendedMessageTriggers() []types.MessageTriggerEnumType {
	return []types.MessageTriggerEnumType{
		types.MessageTriggerEnumTypeBootNotification,
		types.MessageTriggerEnumTypeLogStatusNotification,
		types.MessageTriggerEnumTypeFirmwareStatusNotification,
		types.MessageTriggerEnumTypeHeartbeat,
		types.MessageTriggerEnumTypeMeterValues,
		types.MessageTriggerEnumTypeSignChargePointCertificate,
		types.MessageTriggerEnumTypeStatusNotification,
	}
}

// extendedTriggerStatuses lists TriggerMessageStatusEnumType
// (OCPP 1.6 Security Whitepaper, section 6.17).
func extendedTriggerStatuses() []types.TriggerMessageStatusEnumType {
	return []types.TriggerMessageStatusEnumType{
		types.TriggerMessageStatusEnumTypeAccepted,
		types.TriggerMessageStatusEnumTypeRejected,
		types.TriggerMessageStatusEnumTypeNotImplemented,
	}
}

// certificateUses lists CertificateUseEnumType
// (OCPP 1.6 Security Whitepaper, section 6.4).
func certificateUses() []types.CertificateUseEnumType {
	return []types.CertificateUseEnumType{
		types.CertificateUseEnumTypeCentralSystemRootCertificate,
		types.CertificateUseEnumTypeManufacturerRootCertificate,
	}
}

// certificateStatuses lists CertificateStatusEnumType
// (OCPP 1.6 Security Whitepaper, section 6.3).
func certificateStatuses() []types.CertificateStatusEnumType {
	return []types.CertificateStatusEnumType{
		types.CertificateStatusEnumTypeAccepted,
		types.CertificateStatusEnumTypeFailed,
		types.CertificateStatusEnumTypeRejected,
	}
}

// deleteCertificateStatuses lists DeleteCertificateStatusEnumType
// (OCPP 1.6 Security Whitepaper, section 6.7).
func deleteCertificateStatuses() []types.DeleteCertificateStatusEnumType {
	return []types.DeleteCertificateStatusEnumType{
		types.DeleteCertificateStatusEnumTypeAccepted,
		types.DeleteCertificateStatusEnumTypeFailed,
		types.DeleteCertificateStatusEnumTypeNotFound,
	}
}

// installedCertificateStatuses lists GetInstalledCertificateStatusEnumType
// (OCPP 1.6 Security Whitepaper, section 6.11).
func installedCertificateStatuses() []installedCertificateStatus {
	return []installedCertificateStatus{
		types.GetInstalledCertificateStatusEnumTypeAccepted,
		types.GetInstalledCertificateStatusEnumTypeNotFound,
	}
}

// hashAlgorithms lists HashAlgorithmEnumType
// (OCPP 1.6 Security Whitepaper, section 6.12).
func hashAlgorithms() []types.HashAlgorithmEnumType {
	return []types.HashAlgorithmEnumType{
		types.HashAlgorithmEnumTypeSHA256,
		types.HashAlgorithmEnumTypeSHA384,
		types.HashAlgorithmEnumTypeSHA512,
	}
}

// logTypes lists LogEnumType
// (OCPP 1.6 Security Whitepaper, section 6.13).
func logTypes() []types.LogEnumType {
	return []types.LogEnumType{
		types.LogEnumTypeDiagnosticsLog,
		types.LogEnumTypeSecurityLog,
	}
}

// logStatuses lists LogStatusEnumType
// (OCPP 1.6 Security Whitepaper, section 6.15).
func logStatuses() []types.LogStatusEnumType {
	return []types.LogStatusEnumType{
		types.LogStatusEnumTypeAccepted,
		types.LogStatusEnumTypeRejected,
		types.LogStatusEnumTypeAcceptedCanceled,
	}
}

// updateFirmwareStatuses lists UpdateFirmwareStatusEnumType
// (OCPP 1.6 Security Whitepaper, section 6.18).
func updateFirmwareStatuses() []types.UpdateFirmwareStatusEnumType {
	return []types.UpdateFirmwareStatusEnumType{
		types.UpdateFirmwareStatusEnumTypeAccepted,
		types.UpdateFirmwareStatusEnumTypeRejected,
		types.UpdateFirmwareStatusEnumTypeAcceptedCanceled,
		types.UpdateFirmwareStatusEnumTypeInvalidCertificate,
		types.UpdateFirmwareStatusEnumTypeRevokedCertificate,
	}
}
