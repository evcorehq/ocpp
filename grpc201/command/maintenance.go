package command

import (
	"context"

	"github.com/evcorehq/ocpp201j"
	"github.com/evcorehq/ocpp201messages/clearvariablemonitoring"
	"github.com/evcorehq/ocpp201messages/customerinformation"
	"github.com/evcorehq/ocpp201messages/getlog"
	"github.com/evcorehq/ocpp201messages/getmonitoringreport"
	"github.com/evcorehq/ocpp201messages/setmonitoringbase"
	"github.com/evcorehq/ocpp201messages/setmonitoringlevel"
	"github.com/evcorehq/ocpp201messages/setvariablemonitoring"
	"github.com/evcorehq/ocpp201messages/updatefirmware"
	pb "github.com/evcorehq/ocppapi/ocpp201/command"
)

// ClearVariableMonitoring sends ClearVariableMonitoringRequest to the Charging
// Station (Messages, section 1.10).
func (s *Server) ClearVariableMonitoring(
	ctx context.Context,
	request *pb.ClearVariableMonitoringRequest,
) (*pb.ClearVariableMonitoringResponse, error) {
	return send[
		clearvariablemonitoring.Request, clearvariablemonitoring.Response,
	](
		ctx, s.caller, ocpp201j.ActionClearVariableMonitoring, request,
		new(pb.ClearVariableMonitoringResponse),
	)
}

// CustomerInformation sends CustomerInformationRequest to the Charging Station
// (Messages, section 1.12).
func (s *Server) CustomerInformation(
	ctx context.Context,
	request *pb.CustomerInformationRequest,
) (*pb.CustomerInformationResponse, error) {
	return send[
		customerinformation.Request, customerinformation.Response,
	](
		ctx, s.caller, ocpp201j.ActionCustomerInformation, request,
		new(pb.CustomerInformationResponse),
	)
}

// GetLog sends GetLogRequest to the Charging Station (Messages, section 1.24).
func (s *Server) GetLog(
	ctx context.Context,
	request *pb.GetLogRequest,
) (*pb.GetLogResponse, error) {
	return send[getlog.Request, getlog.Response](
		ctx, s.caller, ocpp201j.ActionGetLog, request,
		new(pb.GetLogResponse),
	)
}

// GetMonitoringReport sends GetMonitoringReportRequest to the Charging Station
// (Messages, section 1.25).
func (s *Server) GetMonitoringReport(
	ctx context.Context,
	request *pb.GetMonitoringReportRequest,
) (*pb.GetMonitoringReportResponse, error) {
	return send[
		getmonitoringreport.Request, getmonitoringreport.Response,
	](
		ctx, s.caller, ocpp201j.ActionGetMonitoringReport, request,
		new(pb.GetMonitoringReportResponse),
	)
}

// SetMonitoringBase sends SetMonitoringBaseRequest to the Charging Station
// (Messages, section 1.53).
func (s *Server) SetMonitoringBase(
	ctx context.Context,
	request *pb.SetMonitoringBaseRequest,
) (*pb.SetMonitoringBaseResponse, error) {
	return send[setmonitoringbase.Request, setmonitoringbase.Response](
		ctx, s.caller, ocpp201j.ActionSetMonitoringBase, request,
		new(pb.SetMonitoringBaseResponse),
	)
}

// SetMonitoringLevel sends SetMonitoringLevelRequest to the Charging Station
// (Messages, section 1.54).
func (s *Server) SetMonitoringLevel(
	ctx context.Context,
	request *pb.SetMonitoringLevelRequest,
) (*pb.SetMonitoringLevelResponse, error) {
	return send[setmonitoringlevel.Request, setmonitoringlevel.Response](
		ctx, s.caller, ocpp201j.ActionSetMonitoringLevel, request,
		new(pb.SetMonitoringLevelResponse),
	)
}

// SetVariableMonitoring sends SetVariableMonitoringRequest to the Charging
// Station (Messages, section 1.56).
func (s *Server) SetVariableMonitoring(
	ctx context.Context,
	request *pb.SetVariableMonitoringRequest,
) (*pb.SetVariableMonitoringResponse, error) {
	return send[
		setvariablemonitoring.Request, setvariablemonitoring.Response,
	](
		ctx, s.caller, ocpp201j.ActionSetVariableMonitoring, request,
		new(pb.SetVariableMonitoringResponse),
	)
}

// UpdateFirmware sends UpdateFirmwareRequest to the Charging Station
// (Messages, section 1.64).
func (s *Server) UpdateFirmware(
	ctx context.Context,
	request *pb.UpdateFirmwareRequest,
) (*pb.UpdateFirmwareResponse, error) {
	return send[updatefirmware.Request, updatefirmware.Response](
		ctx, s.caller, ocpp201j.ActionUpdateFirmware, request,
		new(pb.UpdateFirmwareResponse),
	)
}
