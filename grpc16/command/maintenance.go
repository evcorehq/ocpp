package command

import (
	"context"

	"github.com/evcorehq/ocpp/grpc16/internal/pbconv"
	"github.com/evcorehq/ocpp16messages/getdiagnostics"
	"github.com/evcorehq/ocpp16messages/triggermessage"
	"github.com/evcorehq/ocpp16messages/updatefirmware"
	pb "github.com/evcorehq/ocppapi/ocpp16/command"
)

// GetDiagnostics sends GetDiagnostics.req (OCPP 1.6, section 5.9).
func (s *Server) GetDiagnostics(
	ctx context.Context,
	req *pb.GetDiagnosticsRequest,
) (*pb.GetDiagnosticsResponse, error) {
	request, err := getDiagnosticsRequest(req)
	if err != nil {
		return nil, invalidArgument(err)
	}

	conf, err := send[getdiagnostics.Req, getdiagnostics.Conf](
		ctx, s.caller, req.GetStationId(), request,
	)
	if err != nil {
		return nil, err
	}

	return &pb.GetDiagnosticsResponse{
		FileName: pbconv.OptionalText(conf.FileName()),
	}, nil
}

// TriggerMessage sends TriggerMessage.req (OCPP 1.6, section 5.17).
func (s *Server) TriggerMessage(
	ctx context.Context,
	req *pb.TriggerMessageRequest,
) (*pb.TriggerMessageResponse, error) {
	message, err := pbconv.SpecValue(
		requestedMessageField, req.GetRequestedMessage(), messageTriggers(),
	)
	if err != nil {
		return nil, invalidArgument(err)
	}

	connector, err := pbconv.OptionalInteger(connectorIDField, req.ConnectorId)
	if err != nil {
		return nil, invalidArgument(err)
	}

	request, err := triggermessage.NewReq(triggermessage.ReqFields{
		RequestedMessage: message,
		ConnectorId:      connector,
	})
	if err != nil {
		return nil, invalidArgument(err)
	}

	conf, err := send[triggermessage.Req, triggermessage.Conf](
		ctx, s.caller, req.GetStationId(), request,
	)
	if err != nil {
		return nil, err
	}

	return &pb.TriggerMessageResponse{
		Status: pbconv.ProtoValue[pb.TriggerMessageStatus](
			conf.Status(), triggerMessageStatuses(),
		),
	}, nil
}

// UpdateFirmware sends UpdateFirmware.req (OCPP 1.6, section 5.19).
func (s *Server) UpdateFirmware(
	ctx context.Context,
	req *pb.UpdateFirmwareRequest,
) (*pb.UpdateFirmwareResponse, error) {
	request, err := updateFirmwareRequest(req)
	if err != nil {
		return nil, invalidArgument(err)
	}

	_, err = send[updatefirmware.Req, updatefirmware.Conf](
		ctx, s.caller, req.GetStationId(), request,
	)
	if err != nil {
		return nil, err
	}

	return &pb.UpdateFirmwareResponse{}, nil
}

// getDiagnosticsRequest builds GetDiagnostics.req (OCPP 1.6, section 6.25)
// from its proto request.
func getDiagnosticsRequest(
	req *pb.GetDiagnosticsRequest,
) (getdiagnostics.Req, error) {
	retries, err := pbconv.OptionalInteger(retriesField, req.Retries)
	if err != nil {
		return getdiagnostics.Req{}, err
	}

	interval, err := pbconv.OptionalInteger(
		retryIntervalField, req.RetryInterval,
	)
	if err != nil {
		return getdiagnostics.Req{}, err
	}

	start, err := pbconv.OptionalDateTime("startTime", req.GetStartTime())
	if err != nil {
		return getdiagnostics.Req{}, err
	}

	stop, err := pbconv.OptionalDateTime("stopTime", req.GetStopTime())
	if err != nil {
		return getdiagnostics.Req{}, err
	}

	return getdiagnostics.NewReq(getdiagnostics.ReqFields{
		Location:      req.GetLocation(),
		Retries:       retries,
		RetryInterval: interval,
		StartTime:     start,
		StopTime:      stop,
	}), nil
}

// updateFirmwareRequest builds UpdateFirmware.req (OCPP 1.6, section 6.55)
// from its proto request.
func updateFirmwareRequest(
	req *pb.UpdateFirmwareRequest,
) (updatefirmware.Req, error) {
	retries, err := pbconv.OptionalInteger(retriesField, req.Retries)
	if err != nil {
		return updatefirmware.Req{}, err
	}

	retrieve, err := pbconv.DateTime("retrieveDate", req.GetRetrieveDate())
	if err != nil {
		return updatefirmware.Req{}, err
	}

	interval, err := pbconv.OptionalInteger(
		retryIntervalField, req.RetryInterval,
	)
	if err != nil {
		return updatefirmware.Req{}, err
	}

	return updatefirmware.NewReq(updatefirmware.ReqFields{
		Location:      req.GetLocation(),
		Retries:       retries,
		RetrieveDate:  retrieve,
		RetryInterval: interval,
	}), nil
}
