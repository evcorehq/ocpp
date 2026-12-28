package command

import (
	"context"

	"github.com/evcorehq/ocpp/grpc16/internal/pbconv"
	"github.com/evcorehq/ocpp16messages/getlog"
	"github.com/evcorehq/ocpp16messages/signedupdatefirmware"
	types "github.com/evcorehq/ocpp16types"
	pb "github.com/evcorehq/ocppapi/ocpp16/command"
)

// GetLog sends GetLog.req (OCPP 1.6 Security Whitepaper, use case N01).
func (s *Server) GetLog(
	ctx context.Context,
	req *pb.GetLogRequest,
) (*pb.GetLogResponse, error) {
	request, err := getLogRequest(req)
	if err != nil {
		return nil, invalidArgument(err)
	}

	conf, err := send[getlog.Req, getlog.Conf](
		ctx, s.caller, req.GetStationId(), request,
	)
	if err != nil {
		return nil, err
	}

	return &pb.GetLogResponse{
		Status: pbconv.ProtoValue[pb.LogStatusEnumType](
			conf.Status(), logStatuses(),
		),
		Filename: conf.Filename(),
	}, nil
}

// SignedUpdateFirmware sends SignedUpdateFirmware.req (OCPP 1.6 Security
// Whitepaper, use case L01).
func (s *Server) SignedUpdateFirmware(
	ctx context.Context,
	req *pb.SignedUpdateFirmwareRequest,
) (*pb.SignedUpdateFirmwareResponse, error) {
	request, err := signedUpdateFirmwareRequest(req)
	if err != nil {
		return nil, invalidArgument(err)
	}

	conf, err := send[signedupdatefirmware.Req, signedupdatefirmware.Conf](
		ctx, s.caller, req.GetStationId(), request,
	)
	if err != nil {
		return nil, err
	}

	return &pb.SignedUpdateFirmwareResponse{
		Status: pbconv.ProtoValue[pb.UpdateFirmwareStatusEnumType](
			conf.Status(), updateFirmwareStatuses(),
		),
	}, nil
}

// attempts holds the fields that GetLog.req and SignedUpdateFirmware.req
// share: the id of the request, and how often and when to retry.
type attempts struct {
	requestID types.Integer
	retries   *types.Integer
	interval  *types.Integer
}

// newAttempts reads the shared fields.
func newAttempts(
	requestID int32,
	retries, interval *int32,
) (attempts, error) {
	var (
		result attempts
		err    error
	)

	result.requestID, err = pbconv.Integer("requestId", requestID)
	if err != nil {
		return attempts{}, err
	}

	result.retries, err = pbconv.OptionalInteger(retriesField, retries)
	if err != nil {
		return attempts{}, err
	}

	result.interval, err = pbconv.OptionalInteger(
		retryIntervalField, interval,
	)
	if err != nil {
		return attempts{}, err
	}

	return result, nil
}

// getLogRequest builds GetLog.req (OCPP 1.6 Security Whitepaper, section
// 5.9) from its proto request.
func getLogRequest(req *pb.GetLogRequest) (getlog.Req, error) {
	kind, err := pbconv.SpecValue("logType", req.GetLogType(), logTypes())
	if err != nil {
		return getlog.Req{}, err
	}

	tries, err := newAttempts(
		req.GetRequestId(), req.Retries, req.RetryInterval,
	)
	if err != nil {
		return getlog.Req{}, err
	}

	log, err := logParameters(req.GetLog())
	if err != nil {
		return getlog.Req{}, err
	}

	return getlog.NewReq(getlog.ReqFields{
		LogType:       kind,
		RequestId:     tries.requestID,
		Retries:       tries.retries,
		RetryInterval: tries.interval,
		Log:           log,
	})
}

// logParameters builds a LogParametersType (OCPP 1.6 Security Whitepaper,
// section 6.14) from its proto form.
func logParameters(log *pb.LogParametersType) (types.LogParametersType, error) {
	oldest, err := pbconv.OptionalDateTime(
		"oldestTimestamp", log.GetOldestTimestamp(),
	)
	if err != nil {
		return types.LogParametersType{}, err
	}

	latest, err := pbconv.OptionalDateTime(
		"latestTimestamp", log.GetLatestTimestamp(),
	)
	if err != nil {
		return types.LogParametersType{}, err
	}

	return types.NewLogParametersType(types.LogParametersTypeFields{
		RemoteLocation:  log.GetRemoteLocation(),
		OldestTimestamp: oldest,
		LatestTimestamp: latest,
	})
}

// signedUpdateFirmwareRequest builds SignedUpdateFirmware.req (OCPP 1.6
// Security Whitepaper, section 5.21) from its proto request.
func signedUpdateFirmwareRequest(
	req *pb.SignedUpdateFirmwareRequest,
) (signedupdatefirmware.Req, error) {
	tries, err := newAttempts(
		req.GetRequestId(), req.Retries, req.RetryInterval,
	)
	if err != nil {
		return signedupdatefirmware.Req{}, err
	}

	firmware, err := firmwareType(req.GetFirmware())
	if err != nil {
		return signedupdatefirmware.Req{}, err
	}

	return signedupdatefirmware.NewReq(signedupdatefirmware.ReqFields{
		Retries:       tries.retries,
		RetryInterval: tries.interval,
		RequestId:     tries.requestID,
		Firmware:      firmware,
	}), nil
}

// firmwareType builds a FirmwareType (OCPP 1.6 Security Whitepaper, section
// 6.9) from its proto form.
func firmwareType(firmware *pb.FirmwareType) (types.FirmwareType, error) {
	retrieve, err := pbconv.DateTime(
		"retrieveDateTime", firmware.GetRetrieveDateTime(),
	)
	if err != nil {
		return types.FirmwareType{}, err
	}

	install, err := pbconv.OptionalDateTime(
		"installDateTime", firmware.GetInstallDateTime(),
	)
	if err != nil {
		return types.FirmwareType{}, err
	}

	return types.NewFirmwareType(types.FirmwareTypeFields{
		Location:           firmware.GetLocation(),
		RetrieveDateTime:   retrieve,
		InstallDateTime:    install,
		SigningCertificate: firmware.GetSigningCertificate(),
		Signature:          firmware.GetSignature(),
	})
}
