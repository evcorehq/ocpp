package command

import (
	"context"

	"github.com/evcorehq/ocpp21j"
	"github.com/evcorehq/ocpp21messages/clearvariablemonitoring"
	"github.com/evcorehq/ocpp21messages/customerinformation"
	"github.com/evcorehq/ocpp21messages/getlog"
	"github.com/evcorehq/ocpp21messages/getmonitoringreport"
	"github.com/evcorehq/ocpp21messages/setmonitoringbase"
	"github.com/evcorehq/ocpp21messages/setmonitoringlevel"
	"github.com/evcorehq/ocpp21messages/setvariablemonitoring"
	"github.com/evcorehq/ocpp21messages/updatefirmware"
	pb "github.com/evcorehq/ocppapi/ocpp21/command"
)

// ClearVariableMonitoring sends ClearVariableMonitoringRequest to the Charging
// Station (Messages, section 1.16).
func (s *Server) ClearVariableMonitoring(
	ctx context.Context,
	request *pb.ClearVariableMonitoringRequest,
) (*pb.ClearVariableMonitoringResponse, error) {
	return send[
		clearvariablemonitoring.Request, clearvariablemonitoring.Response,
	](
		ctx, s.caller, ocpp21j.ActionClearVariableMonitoring, request,
		new(pb.ClearVariableMonitoringResponse),
	)
}

// CustomerInformation sends CustomerInformationRequest to the Charging Station
// (Messages, section 1.19).
func (s *Server) CustomerInformation(
	ctx context.Context,
	request *pb.CustomerInformationRequest,
) (*pb.CustomerInformationResponse, error) {
	return send[
		customerinformation.Request, customerinformation.Response,
	](
		ctx, s.caller, ocpp21j.ActionCustomerInformation, request,
		new(pb.CustomerInformationResponse),
	)
}

// GetLog sends GetLogRequest to the Charging Station (Messages, section 1.33).
func (s *Server) GetLog(
	ctx context.Context,
	request *pb.GetLogRequest,
) (*pb.GetLogResponse, error) {
	return send[getlog.Request, getlog.Response](
		ctx, s.caller, ocpp21j.ActionGetLog, request,
		new(pb.GetLogResponse),
	)
}

// GetMonitoringReport sends GetMonitoringReportRequest to the Charging Station
// (Messages, section 1.34).
func (s *Server) GetMonitoringReport(
	ctx context.Context,
	request *pb.GetMonitoringReportRequest,
) (*pb.GetMonitoringReportResponse, error) {
	return send[
		getmonitoringreport.Request, getmonitoringreport.Response,
	](
		ctx, s.caller, ocpp21j.ActionGetMonitoringReport, request,
		new(pb.GetMonitoringReportResponse),
	)
}

// SetMonitoringBase sends SetMonitoringBaseRequest to the Charging Station
// (Messages, section 1.77).
func (s *Server) SetMonitoringBase(
	ctx context.Context,
	request *pb.SetMonitoringBaseRequest,
) (*pb.SetMonitoringBaseResponse, error) {
	return send[setmonitoringbase.Request, setmonitoringbase.Response](
		ctx, s.caller, ocpp21j.ActionSetMonitoringBase, request,
		new(pb.SetMonitoringBaseResponse),
	)
}

// SetMonitoringLevel sends SetMonitoringLevelRequest to the Charging Station
// (Messages, section 1.78).
func (s *Server) SetMonitoringLevel(
	ctx context.Context,
	request *pb.SetMonitoringLevelRequest,
) (*pb.SetMonitoringLevelResponse, error) {
	return send[setmonitoringlevel.Request, setmonitoringlevel.Response](
		ctx, s.caller, ocpp21j.ActionSetMonitoringLevel, request,
		new(pb.SetMonitoringLevelResponse),
	)
}

// SetVariableMonitoring sends SetVariableMonitoringRequest to the Charging
// Station (Messages, section 1.80).
func (s *Server) SetVariableMonitoring(
	ctx context.Context,
	request *pb.SetVariableMonitoringRequest,
) (*pb.SetVariableMonitoringResponse, error) {
	return send[
		setvariablemonitoring.Request, setvariablemonitoring.Response,
	](
		ctx, s.caller, ocpp21j.ActionSetVariableMonitoring, request,
		new(pb.SetVariableMonitoringResponse),
	)
}

// UpdateFirmware sends UpdateFirmwareRequest to the Charging Station
// (Messages, section 1.89).
func (s *Server) UpdateFirmware(
	ctx context.Context,
	request *pb.UpdateFirmwareRequest,
) (*pb.UpdateFirmwareResponse, error) {
	return send[updatefirmware.Request, updatefirmware.Response](
		ctx, s.caller, ocpp21j.ActionUpdateFirmware, request,
		new(pb.UpdateFirmwareResponse),
	)
}
