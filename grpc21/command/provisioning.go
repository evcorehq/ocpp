package command

import (
	"context"

	"github.com/evcorehq/ocpp21j"
	"github.com/evcorehq/ocpp21messages/getbasereport"
	"github.com/evcorehq/ocpp21messages/getreport"
	"github.com/evcorehq/ocpp21messages/getvariables"
	"github.com/evcorehq/ocpp21messages/reset"
	"github.com/evcorehq/ocpp21messages/setnetworkprofile"
	"github.com/evcorehq/ocpp21messages/setvariables"
	pb "github.com/evcorehq/ocppapi/ocpp21/command"
)

// GetBaseReport sends GetBaseReportRequest to the Charging Station (Messages,
// section 1.24).
func (s *Server) GetBaseReport(
	ctx context.Context,
	request *pb.GetBaseReportRequest,
) (*pb.GetBaseReportResponse, error) {
	return send[getbasereport.Request, getbasereport.Response](
		ctx, s.caller, ocpp21j.ActionGetBaseReport, request,
		new(pb.GetBaseReportResponse),
	)
}

// GetReport sends GetReportRequest to the Charging Station (Messages, section
// 1.36).
func (s *Server) GetReport(
	ctx context.Context,
	request *pb.GetReportRequest,
) (*pb.GetReportResponse, error) {
	return send[getreport.Request, getreport.Response](
		ctx, s.caller, ocpp21j.ActionGetReport, request,
		new(pb.GetReportResponse),
	)
}

// GetVariables sends GetVariablesRequest to the Charging Station (Messages,
// section 1.39).
func (s *Server) GetVariables(
	ctx context.Context,
	request *pb.GetVariablesRequest,
) (*pb.GetVariablesResponse, error) {
	return send[getvariables.Request, getvariables.Response](
		ctx, s.caller, ocpp21j.ActionGetVariables, request,
		new(pb.GetVariablesResponse),
	)
}

// Reset sends ResetRequest to the Charging Station (Messages, section 1.70).
func (s *Server) Reset(
	ctx context.Context,
	request *pb.ResetRequest,
) (*pb.ResetResponse, error) {
	return send[reset.Request, reset.Response](
		ctx, s.caller, ocpp21j.ActionReset, request,
		new(pb.ResetResponse),
	)
}

// SetNetworkProfile sends SetNetworkProfileRequest to the Charging Station
// (Messages, section 1.79).
func (s *Server) SetNetworkProfile(
	ctx context.Context,
	request *pb.SetNetworkProfileRequest,
) (*pb.SetNetworkProfileResponse, error) {
	return send[setnetworkprofile.Request, setnetworkprofile.Response](
		ctx, s.caller, ocpp21j.ActionSetNetworkProfile, request,
		new(pb.SetNetworkProfileResponse),
	)
}

// SetVariables sends SetVariablesRequest to the Charging Station (Messages,
// section 1.81).
func (s *Server) SetVariables(
	ctx context.Context,
	request *pb.SetVariablesRequest,
) (*pb.SetVariablesResponse, error) {
	return send[setvariables.Request, setvariables.Response](
		ctx, s.caller, ocpp21j.ActionSetVariables, request,
		new(pb.SetVariablesResponse),
	)
}
