package command

import (
	"context"

	pb "github.com/evcorehq/ocppapi/command"
)

// AdjustPeriodicEventStream implements [pb.CommandServiceServer].
func (s *Server) AdjustPeriodicEventStream(
	ctx context.Context,
	request *pb.AdjustPeriodicEventStreamRequest,
) (*pb.AdjustPeriodicEventStreamResponse, error) {
	return send(
		ctx,
		s.sender,
		request,
		new(pb.AdjustPeriodicEventStreamResponse),
	)
}

// ClearVariableMonitoring implements [pb.CommandServiceServer].
func (s *Server) ClearVariableMonitoring(
	ctx context.Context,
	request *pb.ClearVariableMonitoringRequest,
) (*pb.ClearVariableMonitoringResponse, error) {
	return send(ctx, s.sender, request, new(pb.ClearVariableMonitoringResponse))
}

// GetMonitoringReport implements [pb.CommandServiceServer].
func (s *Server) GetMonitoringReport(
	ctx context.Context,
	request *pb.GetMonitoringReportRequest,
) (*pb.GetMonitoringReportResponse, error) {
	return send(ctx, s.sender, request, new(pb.GetMonitoringReportResponse))
}

// GetPeriodicEventStream implements [pb.CommandServiceServer].
func (s *Server) GetPeriodicEventStream(
	ctx context.Context,
	request *pb.GetPeriodicEventStreamRequest,
) (*pb.GetPeriodicEventStreamResponse, error) {
	return send(ctx, s.sender, request, new(pb.GetPeriodicEventStreamResponse))
}

// SetMonitoringBase implements [pb.CommandServiceServer].
func (s *Server) SetMonitoringBase(
	ctx context.Context,
	request *pb.SetMonitoringBaseRequest,
) (*pb.SetMonitoringBaseResponse, error) {
	return send(ctx, s.sender, request, new(pb.SetMonitoringBaseResponse))
}

// SetMonitoringLevel implements [pb.CommandServiceServer].
func (s *Server) SetMonitoringLevel(
	ctx context.Context,
	request *pb.SetMonitoringLevelRequest,
) (*pb.SetMonitoringLevelResponse, error) {
	return send(ctx, s.sender, request, new(pb.SetMonitoringLevelResponse))
}

// SetVariableMonitoring implements [pb.CommandServiceServer].
func (s *Server) SetVariableMonitoring(
	ctx context.Context,
	request *pb.SetVariableMonitoringRequest,
) (*pb.SetVariableMonitoringResponse, error) {
	return send(ctx, s.sender, request, new(pb.SetVariableMonitoringResponse))
}
