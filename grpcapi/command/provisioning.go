package command

import (
	"context"

	pb "github.com/evcorehq/ocppapi/command"
)

// ChangeConfiguration implements [pb.CommandServiceServer].
func (s *Server) ChangeConfiguration(
	ctx context.Context,
	request *pb.ChangeConfigurationRequest,
) (*pb.ChangeConfigurationResponse, error) {
	return send(ctx, s.sender, request, new(pb.ChangeConfigurationResponse))
}

// GetBaseReport implements [pb.CommandServiceServer].
func (s *Server) GetBaseReport(
	ctx context.Context,
	request *pb.GetBaseReportRequest,
) (*pb.GetBaseReportResponse, error) {
	return send(ctx, s.sender, request, new(pb.GetBaseReportResponse))
}

// GetConfiguration implements [pb.CommandServiceServer].
func (s *Server) GetConfiguration(
	ctx context.Context,
	request *pb.GetConfigurationRequest,
) (*pb.GetConfigurationResponse, error) {
	return send(ctx, s.sender, request, new(pb.GetConfigurationResponse))
}

// GetReport implements [pb.CommandServiceServer].
func (s *Server) GetReport(
	ctx context.Context,
	request *pb.GetReportRequest,
) (*pb.GetReportResponse, error) {
	return send(ctx, s.sender, request, new(pb.GetReportResponse))
}

// GetVariables implements [pb.CommandServiceServer].
func (s *Server) GetVariables(
	ctx context.Context,
	request *pb.GetVariablesRequest,
) (*pb.GetVariablesResponse, error) {
	return send(ctx, s.sender, request, new(pb.GetVariablesResponse))
}

// SetNetworkProfile implements [pb.CommandServiceServer].
func (s *Server) SetNetworkProfile(
	ctx context.Context,
	request *pb.SetNetworkProfileRequest,
) (*pb.SetNetworkProfileResponse, error) {
	return send(ctx, s.sender, request, new(pb.SetNetworkProfileResponse))
}

// SetVariables implements [pb.CommandServiceServer].
func (s *Server) SetVariables(
	ctx context.Context,
	request *pb.SetVariablesRequest,
) (*pb.SetVariablesResponse, error) {
	return send(ctx, s.sender, request, new(pb.SetVariablesResponse))
}
