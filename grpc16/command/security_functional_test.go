//go:build !unit && !integration

package command_test

import (
	"context"
	"testing"

	"github.com/evcorehq/ocpp/grpc16/command"
	pb "github.com/evcorehq/ocppapi/ocpp16/command"
	"google.golang.org/protobuf/proto"
)

const (
	// requestID is the requestId of a log upload or a firmware update.
	requestID = 5
	// noConnector is a connectorId that names the whole Charge Point.
	noConnector = 0
	// certificate stands in for a certificate in PEM.
	certificate = "PEM"
	// signature is the Base64 signature of a firmware.
	signature = "AA=="
	// hash and serial identify a certificate.
	hash   = "AB12"
	serial = "FFF"
	// failedReply is a .conf with the status Failed.
	failedReply = `{"status":"Failed"}`
)

// The enum values of the tests.
//
//nolint:revive // the generated names are long.
const (
	rootCertificate = pb.
			CertificateUseEnumType_CERTIFICATE_USE_ENUM_TYPE_CENTRAL_SYSTEM_ROOT_CERTIFICATE
	noCertificateType = pb.
				CertificateUseEnumType_CERTIFICATE_USE_ENUM_TYPE_UNSPECIFIED
	sha384 = pb.
		HashAlgorithmEnumType_HASH_ALGORITHM_ENUM_TYPE_SHA384
	noHash = pb.
		HashAlgorithmEnumType_HASH_ALGORITHM_ENUM_TYPE_UNSPECIFIED
	securityLog = pb.LogEnumType_LOG_ENUM_TYPE_SECURITY_LOG
	noLog       = pb.LogEnumType_LOG_ENUM_TYPE_UNSPECIFIED
	notFound    = pb.
			DeleteCertificateStatusEnumType_DELETE_CERTIFICATE_STATUS_ENUM_TYPE_NOT_FOUND
	installed = pb.
			GetInstalledCertificateStatusEnumType_GET_INSTALLED_CERTIFICATE_STATUS_ENUM_TYPE_ACCEPTED
	uploads = pb.
		LogStatusEnumType_LOG_STATUS_ENUM_TYPE_ACCEPTED_CANCELED
	failed = pb.
		CertificateStatusEnumType_CERTIFICATE_STATUS_ENUM_TYPE_FAILED
	badCertificate = pb.
			CertificateSignedStatusEnumType_CERTIFICATE_SIGNED_STATUS_ENUM_TYPE_REJECTED
	signRequest = pb.
			MessageTriggerEnumType_MESSAGE_TRIGGER_ENUM_TYPE_SIGN_CHARGE_POINT_CERTIFICATE
	noMessage = pb.
			MessageTriggerEnumType_MESSAGE_TRIGGER_ENUM_TYPE_UNSPECIFIED
	notImplemented = pb.
			TriggerMessageStatusEnumType_TRIGGER_MESSAGE_STATUS_ENUM_TYPE_NOT_IMPLEMENTED
	revoked = pb.
		UpdateFirmwareStatusEnumType_UPDATE_FIRMWARE_STATUS_ENUM_TYPE_REVOKED_CERTIFICATE
)

// hashJSON is the certificateHashData of [hashData].
const hashJSON = `{"hashAlgorithm":"SHA384","issuerNameHash":"AB12",` +
	`"issuerKeyHash":"AB12","serialNumber":"FFF"}`

// hashData identifies a certificate by the hashes of algorithm.
func hashData(
	algorithm pb.HashAlgorithmEnumType,
) *pb.CertificateHashDataType {
	return &pb.CertificateHashDataType{
		HashAlgorithm:  algorithm,
		IssuerNameHash: hash,
		IssuerKeyHash:  hash,
		SerialNumber:   serial,
	}
}

// logRequest asks for the log of the given type.
func logRequest(kind pb.LogEnumType) *pb.GetLogRequest {
	return &pb.GetLogRequest{
		StationId:     station,
		LogType:       kind,
		RequestId:     requestID,
		Retries:       new(int32(retries)),
		RetryInterval: new(int32(retryInterval)),
		Log: &pb.LogParametersType{
			RemoteLocation:  location,
			OldestTimestamp: afternoon(),
			LatestTimestamp: afternoon(),
		},
	}
}

// firmwareRequest asks for an update to the firmware.
func firmwareRequest(
	firmware *pb.FirmwareType,
) *pb.SignedUpdateFirmwareRequest {
	return &pb.SignedUpdateFirmwareRequest{
		StationId:     station,
		Retries:       new(int32(retries)),
		RetryInterval: new(int32(retryInterval)),
		RequestId:     requestID,
		Firmware:      firmware,
	}
}

// certificateOperations lists the operations on root certificates.
func certificateOperations(ctx context.Context) map[string]operation {
	return map[string]operation{
		"DeleteCertificate": {
			call: func(server *command.Server) (proto.Message, error) {
				return server.DeleteCertificate(
					ctx, &pb.DeleteCertificateRequest{
						StationId:           station,
						CertificateHashData: hashData(sha384),
					},
				)
			},
			action:  "DeleteCertificate",
			payload: `{"certificateHashData":` + hashJSON + `}`,
			reply:   `{"status":"NotFound"}`,
			want:    &pb.DeleteCertificateResponse{Status: notFound},
		},
		"GetInstalledCertificateIds": {
			call: func(server *command.Server) (proto.Message, error) {
				return server.GetInstalledCertificateIds(
					ctx, &pb.GetInstalledCertificateIdsRequest{
						StationId:       station,
						CertificateType: rootCertificate,
					},
				)
			},
			action:  "GetInstalledCertificateIds",
			payload: `{"certificateType":"CentralSystemRootCertificate"}`,
			reply: `{"status":"Accepted","certificateHashData":[` +
				hashJSON + `]}`,
			want: &pb.GetInstalledCertificateIdsResponse{
				Status: installed,
				CertificateHashData: []*pb.CertificateHashDataType{
					hashData(sha384),
				},
			},
		},
		"InstallCertificate": {
			call: func(server *command.Server) (proto.Message, error) {
				return server.InstallCertificate(
					ctx, &pb.InstallCertificateRequest{
						StationId:       station,
						CertificateType: rootCertificate,
						Certificate:     certificate,
					},
				)
			},
			action: "InstallCertificate",
			payload: `{"certificateType":"CentralSystemRootCertificate",` +
				`"certificate":"PEM"}`,
			reply: failedReply,
			want:  &pb.InstallCertificateResponse{Status: failed},
		},
	}
}

// renewalOperations lists the operations that renew the certificate of the
// Charge Point.
func renewalOperations(ctx context.Context) map[string]operation {
	return map[string]operation{
		"CertificateSigned": {
			call: func(server *command.Server) (proto.Message, error) {
				return server.CertificateSigned(
					ctx, &pb.CertificateSignedRequest{
						StationId:        station,
						CertificateChain: certificate,
					},
				)
			},
			action:  "CertificateSigned",
			payload: `{"certificateChain":"PEM"}`,
			reply:   `{"status":"Rejected"}`,
			want:    &pb.CertificateSignedResponse{Status: badCertificate},
		},
		"ExtendedTriggerMessage": {
			call: func(server *command.Server) (proto.Message, error) {
				return server.ExtendedTriggerMessage(
					ctx, &pb.ExtendedTriggerMessageRequest{
						StationId:        station,
						RequestedMessage: signRequest,
						ConnectorId:      nil,
					},
				)
			},
			action:  "ExtendedTriggerMessage",
			payload: `{"requestedMessage":"SignChargePointCertificate"}`,
			reply:   `{"status":"NotImplemented"}`,
			want:    &pb.ExtendedTriggerMessageResponse{Status: notImplemented},
		},
	}
}

// signedOperations lists GetLog and SignedUpdateFirmware.
func signedOperations(ctx context.Context) map[string]operation {
	return map[string]operation{
		"GetLog": {
			call: func(server *command.Server) (proto.Message, error) {
				return server.GetLog(ctx, logRequest(securityLog))
			},
			action: "GetLog",
			payload: `{"logType":"SecurityLog","requestId":5,"retries":2,` +
				`"retryInterval":60,"log":{` +
				`"remoteLocation":"https://example.com/files",` +
				`"oldestTimestamp":"2026-12-21T13:00:00Z",` +
				`"latestTimestamp":"2026-12-21T13:00:00Z"}}`,
			reply: `{"status":"AcceptedCanceled","filename":"cp.log"}`,
			want: &pb.GetLogResponse{
				Status: uploads, Filename: new("cp.log"),
			},
		},
		"SignedUpdateFirmware": {
			call: func(server *command.Server) (proto.Message, error) {
				request := firmwareRequest(&pb.FirmwareType{
					Location:           location,
					RetrieveDateTime:   afternoon(),
					InstallDateTime:    afternoon(),
					SigningCertificate: certificate,
					Signature:          signature,
				})

				return server.SignedUpdateFirmware(ctx, request)
			},
			action: "SignedUpdateFirmware",
			payload: `{"retries":2,"retryInterval":60,"requestId":5,` +
				`"firmware":{"location":"https://example.com/files",` +
				`"retrieveDateTime":"2026-12-21T13:00:00Z",` +
				`"installDateTime":"2026-12-21T13:00:00Z",` +
				`"signingCertificate":"PEM","signature":"AA=="}}`,
			reply: `{"status":"RevokedCertificate"}`,
			want:  &pb.SignedUpdateFirmwareResponse{Status: revoked},
		},
	}
}

// Each request that breaks the Security Whitepaper is refused before
// anything is sent.
func TestServer_securityRefusals(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	for name, call := range map[string]func(
		server *command.Server,
	) (proto.Message, error){
		"DeleteCertificate without hashAlgorithm": func(
			server *command.Server,
		) (proto.Message, error) {
			return server.DeleteCertificate(ctx, &pb.DeleteCertificateRequest{
				StationId: station, CertificateHashData: hashData(noHash),
			})
		},
		"GetInstalledCertificateIds without type": func(
			server *command.Server,
		) (proto.Message, error) {
			return server.GetInstalledCertificateIds(
				ctx, &pb.GetInstalledCertificateIdsRequest{
					StationId: station, CertificateType: noCertificateType,
				},
			)
		},
		"GetLog without logType": func(
			server *command.Server,
		) (proto.Message, error) {
			return server.GetLog(ctx, logRequest(noLog))
		},
		"InstallCertificate without type": func(
			server *command.Server,
		) (proto.Message, error) {
			return server.InstallCertificate(
				ctx, &pb.InstallCertificateRequest{
					StationId: station, CertificateType: noCertificateType,
					Certificate: certificate,
				},
			)
		},
		"SignedUpdateFirmware without firmware": func(
			server *command.Server,
		) (proto.Message, error) {
			return server.SignedUpdateFirmware(ctx, firmwareRequest(nil))
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checkRefusal(t, call)
		})
	}
}

// ExtendedTriggerMessage needs a requestedMessage, and its connectorId is
// greater than 0 (OCPP 1.6 Security Whitepaper, section 5.5).
func TestServer_triggerRefusals(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	for name, call := range map[string]func(
		server *command.Server,
	) (proto.Message, error){
		"ExtendedTriggerMessage without requestedMessage": func(
			server *command.Server,
		) (proto.Message, error) {
			return server.ExtendedTriggerMessage(
				ctx, &pb.ExtendedTriggerMessageRequest{
					StationId: station, RequestedMessage: noMessage,
					ConnectorId: nil,
				},
			)
		},
		"ExtendedTriggerMessage for connector 0": func(
			server *command.Server,
		) (proto.Message, error) {
			return server.ExtendedTriggerMessage(
				ctx, &pb.ExtendedTriggerMessageRequest{
					StationId: station, RequestedMessage: signRequest,
					ConnectorId: new(int32(noConnector)),
				},
			)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checkRefusal(t, call)
		})
	}
}
