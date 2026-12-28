package command

import (
	"context"

	"github.com/evcorehq/ocpp201j"
	"github.com/evcorehq/ocpp201messages/getbasereport"
	"github.com/evcorehq/ocpp201messages/getreport"
	"github.com/evcorehq/ocpp201messages/getvariables"
	"github.com/evcorehq/ocpp201messages/reset"
	"github.com/evcorehq/ocpp201messages/setnetworkprofile"
	"github.com/evcorehq/ocpp201messages/setvariables"
	pb "github.com/evcorehq/ocppapi/ocpp201/command"
)

// GetBaseReport sends GetBaseReportRequest to the Charging Station (Messages,
// section 1.17).
func (s *Server) GetBaseReport(
	ctx context.Context,
	request *pb.GetBaseReportRequest,
) (*pb.GetBaseReportResponse, error) {
	return send[getbasereport.Request, getbasereport.Response](
		ctx, s.caller, ocpp201j.ActionGetBaseReport, request,
		new(pb.GetBaseReportResponse),
	)
}

// GetReport sends GetReportRequest to the Charging Station (Messages, section
// 1.26).
func (s *Server) GetReport(
	ctx context.Context,
	request *pb.GetReportRequest,
) (*pb.GetReportResponse, error) {
	return send[getreport.Request, getreport.Response](
		ctx, s.caller, ocpp201j.ActionGetReport, request,
		new(pb.GetReportResponse),
	)
}

// GetVariables sends GetVariablesRequest to the Charging Station (Messages,
// section 1.28).
func (s *Server) GetVariables(
	ctx context.Context,
	request *pb.GetVariablesRequest,
) (*pb.GetVariablesResponse, error) {
	return send[getvariables.Request, getvariables.Response](
		ctx, s.caller, ocpp201j.ActionGetVariables, request,
		new(pb.GetVariablesResponse),
	)
}

// Reset sends ResetRequest to the Charging Station (Messages, section 1.48).
func (s *Server) Reset(
	ctx context.Context,
	request *pb.ResetRequest,
) (*pb.ResetResponse, error) {
	return send[reset.Request, reset.Response](
		ctx, s.caller, ocpp201j.ActionReset, request,
		new(pb.ResetResponse),
	)
}

// SetNetworkProfile sends SetNetworkProfileRequest to the Charging Station
// (Messages, section 1.55).
func (s *Server) SetNetworkProfile(
	ctx context.Context,
	request *pb.SetNetworkProfileRequest,
) (*pb.SetNetworkProfileResponse, error) {
	return send[setnetworkprofile.Request, setnetworkprofile.Response](
		ctx, s.caller, ocpp201j.ActionSetNetworkProfile, request,
		new(pb.SetNetworkProfileResponse),
	)
}

// SetVariables sends SetVariablesRequest to the Charging Station (Messages,
// section 1.57).
func (s *Server) SetVariables(
	ctx context.Context,
	request *pb.SetVariablesRequest,
) (*pb.SetVariablesResponse, error) {
	return send[setvariables.Request, setvariables.Response](
		ctx, s.caller, ocpp201j.ActionSetVariables, request,
		new(pb.SetVariablesResponse),
	)
}
