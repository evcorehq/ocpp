package command

import (
	"context"

	pb "github.com/evcorehq/ocppapi/command"
)

// CancelReservation implements [pb.CommandServiceServer].
func (s *Server) CancelReservation(
	ctx context.Context,
	request *pb.CancelReservationRequest,
) (*pb.CancelReservationResponse, error) {
	return send(ctx, s.sender, request, new(pb.CancelReservationResponse))
}

// ClearCache implements [pb.CommandServiceServer].
func (s *Server) ClearCache(
	ctx context.Context,
	request *pb.ClearCacheRequest,
) (*pb.ClearCacheResponse, error) {
	return send(ctx, s.sender, request, new(pb.ClearCacheResponse))
}

// GetLocalListVersion implements [pb.CommandServiceServer].
func (s *Server) GetLocalListVersion(
	ctx context.Context,
	request *pb.GetLocalListVersionRequest,
) (*pb.GetLocalListVersionResponse, error) {
	return send(ctx, s.sender, request, new(pb.GetLocalListVersionResponse))
}

// ReserveNow implements [pb.CommandServiceServer].
func (s *Server) ReserveNow(
	ctx context.Context,
	request *pb.ReserveNowRequest,
) (*pb.ReserveNowResponse, error) {
	return send(ctx, s.sender, request, new(pb.ReserveNowResponse))
}

// SendLocalList implements [pb.CommandServiceServer].
func (s *Server) SendLocalList(
	ctx context.Context,
	request *pb.SendLocalListRequest,
) (*pb.SendLocalListResponse, error) {
	return send(ctx, s.sender, request, new(pb.SendLocalListResponse))
}
