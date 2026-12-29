package command

import (
	"context"

	pb "github.com/evcorehq/ocppapi/command"
)

// AFRRSignal implements [pb.CommandServiceServer].
func (s *Server) AFRRSignal(
	ctx context.Context,
	request *pb.AFRRSignalRequest,
) (*pb.AFRRSignalResponse, error) {
	return send(ctx, s.sender, request, new(pb.AFRRSignalResponse))
}

// ClearChargingProfile implements [pb.CommandServiceServer].
func (s *Server) ClearChargingProfile(
	ctx context.Context,
	request *pb.ClearChargingProfileRequest,
) (*pb.ClearChargingProfileResponse, error) {
	return send(ctx, s.sender, request, new(pb.ClearChargingProfileResponse))
}

// GetChargingProfiles implements [pb.CommandServiceServer].
func (s *Server) GetChargingProfiles(
	ctx context.Context,
	request *pb.GetChargingProfilesRequest,
) (*pb.GetChargingProfilesResponse, error) {
	return send(ctx, s.sender, request, new(pb.GetChargingProfilesResponse))
}

// GetCompositeSchedule implements [pb.CommandServiceServer].
func (s *Server) GetCompositeSchedule(
	ctx context.Context,
	request *pb.GetCompositeScheduleRequest,
) (*pb.GetCompositeScheduleResponse, error) {
	return send(ctx, s.sender, request, new(pb.GetCompositeScheduleResponse))
}

// NotifyAllowedEnergyTransfer implements [pb.CommandServiceServer].
func (s *Server) NotifyAllowedEnergyTransfer(
	ctx context.Context,
	request *pb.NotifyAllowedEnergyTransferRequest,
) (*pb.NotifyAllowedEnergyTransferResponse, error) {
	return send(
		ctx,
		s.sender,
		request,
		new(pb.NotifyAllowedEnergyTransferResponse),
	)
}

// SetChargingProfile implements [pb.CommandServiceServer].
func (s *Server) SetChargingProfile(
	ctx context.Context,
	request *pb.SetChargingProfileRequest,
) (*pb.SetChargingProfileResponse, error) {
	return send(ctx, s.sender, request, new(pb.SetChargingProfileResponse))
}

// UpdateDynamicSchedule implements [pb.CommandServiceServer].
func (s *Server) UpdateDynamicSchedule(
	ctx context.Context,
	request *pb.UpdateDynamicScheduleRequest,
) (*pb.UpdateDynamicScheduleResponse, error) {
	return send(ctx, s.sender, request, new(pb.UpdateDynamicScheduleResponse))
}

// UsePriorityCharging implements [pb.CommandServiceServer].
func (s *Server) UsePriorityCharging(
	ctx context.Context,
	request *pb.UsePriorityChargingRequest,
) (*pb.UsePriorityChargingResponse, error) {
	return send(ctx, s.sender, request, new(pb.UsePriorityChargingResponse))
}
