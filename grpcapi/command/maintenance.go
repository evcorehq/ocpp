package command

import (
	"context"

	pb "github.com/evcorehq/ocppapi/command"
)

// CustomerInformation implements [pb.CommandServiceServer].
func (s *Server) CustomerInformation(
	ctx context.Context,
	request *pb.CustomerInformationRequest,
) (*pb.CustomerInformationResponse, error) {
	return send(ctx, s.sender, request, new(pb.CustomerInformationResponse))
}

// GetDiagnostics implements [pb.CommandServiceServer].
func (s *Server) GetDiagnostics(
	ctx context.Context,
	request *pb.GetDiagnosticsRequest,
) (*pb.GetDiagnosticsResponse, error) {
	return send(ctx, s.sender, request, new(pb.GetDiagnosticsResponse))
}

// GetLog implements [pb.CommandServiceServer].
func (s *Server) GetLog(
	ctx context.Context,
	request *pb.GetLogRequest,
) (*pb.GetLogResponse, error) {
	return send(ctx, s.sender, request, new(pb.GetLogResponse))
}

// PublishFirmware implements [pb.CommandServiceServer].
func (s *Server) PublishFirmware(
	ctx context.Context,
	request *pb.PublishFirmwareRequest,
) (*pb.PublishFirmwareResponse, error) {
	return send(ctx, s.sender, request, new(pb.PublishFirmwareResponse))
}

// UnpublishFirmware implements [pb.CommandServiceServer].
func (s *Server) UnpublishFirmware(
	ctx context.Context,
	request *pb.UnpublishFirmwareRequest,
) (*pb.UnpublishFirmwareResponse, error) {
	return send(ctx, s.sender, request, new(pb.UnpublishFirmwareResponse))
}

// UpdateFirmware implements [pb.CommandServiceServer].
func (s *Server) UpdateFirmware(
	ctx context.Context,
	request *pb.UpdateFirmwareRequest,
) (*pb.UpdateFirmwareResponse, error) {
	return send(ctx, s.sender, request, new(pb.UpdateFirmwareResponse))
}
