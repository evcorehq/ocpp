package command

import (
	"context"

	pb "github.com/evcorehq/ocppapi/command"
)

// ClearDERControl implements [pb.CommandServiceServer].
func (s *Server) ClearDERControl(
	ctx context.Context,
	request *pb.ClearDERControlRequest,
) (*pb.ClearDERControlResponse, error) {
	return send(ctx, s.sender, request, new(pb.ClearDERControlResponse))
}

// GetDERControl implements [pb.CommandServiceServer].
func (s *Server) GetDERControl(
	ctx context.Context,
	request *pb.GetDERControlRequest,
) (*pb.GetDERControlResponse, error) {
	return send(ctx, s.sender, request, new(pb.GetDERControlResponse))
}

// SetDERControl implements [pb.CommandServiceServer].
func (s *Server) SetDERControl(
	ctx context.Context,
	request *pb.SetDERControlRequest,
) (*pb.SetDERControlResponse, error) {
	return send(ctx, s.sender, request, new(pb.SetDERControlResponse))
}
