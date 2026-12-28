package command

import (
	"context"

	"github.com/evcorehq/ocpp21j"
	"github.com/evcorehq/ocpp21messages/afrrsignal"
	"github.com/evcorehq/ocpp21messages/clearchargingprofile"
	"github.com/evcorehq/ocpp21messages/getchargingprofiles"
	"github.com/evcorehq/ocpp21messages/getcompositeschedule"
	"github.com/evcorehq/ocpp21messages/notifyallowedenergytransfer"
	"github.com/evcorehq/ocpp21messages/setchargingprofile"
	"github.com/evcorehq/ocpp21messages/updatedynamicschedule"
	"github.com/evcorehq/ocpp21messages/useprioritycharging"
	pb "github.com/evcorehq/ocppapi/ocpp21/command"
)

// AFRRSignal sends AFRRSignalRequest to the Charging Station (Messages,
// section 1.2).
func (s *Server) AFRRSignal(
	ctx context.Context,
	request *pb.AFRRSignalRequest,
) (*pb.AFRRSignalResponse, error) {
	return send[
		afrrsignal.Request, afrrsignal.Response,
	](
		ctx, s.caller, ocpp21j.ActionAFRRSignal, request,
		new(pb.AFRRSignalResponse),
	)
}

// ClearChargingProfile sends ClearChargingProfileRequest to the Charging
// Station (Messages, section 1.11).
func (s *Server) ClearChargingProfile(
	ctx context.Context,
	request *pb.ClearChargingProfileRequest,
) (*pb.ClearChargingProfileResponse, error) {
	return send[
		clearchargingprofile.Request, clearchargingprofile.Response,
	](
		ctx, s.caller, ocpp21j.ActionClearChargingProfile, request,
		new(pb.ClearChargingProfileResponse),
	)
}

// GetChargingProfiles sends GetChargingProfilesRequest to the Charging
// Station (Messages, section 1.27).
func (s *Server) GetChargingProfiles(
	ctx context.Context,
	request *pb.GetChargingProfilesRequest,
) (*pb.GetChargingProfilesResponse, error) {
	return send[
		getchargingprofiles.Request, getchargingprofiles.Response,
	](
		ctx, s.caller, ocpp21j.ActionGetChargingProfiles, request,
		new(pb.GetChargingProfilesResponse),
	)
}

// GetCompositeSchedule sends GetCompositeScheduleRequest to the Charging
// Station (Messages, section 1.28).
func (s *Server) GetCompositeSchedule(
	ctx context.Context,
	request *pb.GetCompositeScheduleRequest,
) (*pb.GetCompositeScheduleResponse, error) {
	return send[
		getcompositeschedule.Request, getcompositeschedule.Response,
	](
		ctx, s.caller, ocpp21j.ActionGetCompositeSchedule, request,
		new(pb.GetCompositeScheduleResponse),
	)
}

// NotifyAllowedEnergyTransfer sends NotifyAllowedEnergyTransferRequest to
// the Charging Station (Messages, section 1.44).
func (s *Server) NotifyAllowedEnergyTransfer(
	ctx context.Context,
	request *pb.NotifyAllowedEnergyTransferRequest,
) (*pb.NotifyAllowedEnergyTransferResponse, error) {
	return send[
		notifyallowedenergytransfer.Request,
		notifyallowedenergytransfer.Response,
	](
		ctx, s.caller, ocpp21j.ActionNotifyAllowedEnergyTransfer, request,
		new(pb.NotifyAllowedEnergyTransferResponse),
	)
}

// SetChargingProfile sends SetChargingProfileRequest to the Charging Station
// (Messages, section 1.73).
func (s *Server) SetChargingProfile(
	ctx context.Context,
	request *pb.SetChargingProfileRequest,
) (*pb.SetChargingProfileResponse, error) {
	return send[
		setchargingprofile.Request, setchargingprofile.Response,
	](
		ctx, s.caller, ocpp21j.ActionSetChargingProfile, request,
		new(pb.SetChargingProfileResponse),
	)
}

// UpdateDynamicSchedule sends UpdateDynamicScheduleRequest to the Charging
// Station (Messages, section 1.88).
func (s *Server) UpdateDynamicSchedule(
	ctx context.Context,
	request *pb.UpdateDynamicScheduleRequest,
) (*pb.UpdateDynamicScheduleResponse, error) {
	return send[
		updatedynamicschedule.Request, updatedynamicschedule.Response,
	](
		ctx, s.caller, ocpp21j.ActionUpdateDynamicSchedule, request,
		new(pb.UpdateDynamicScheduleResponse),
	)
}

// UsePriorityCharging sends UsePriorityChargingRequest to the Charging
// Station (Messages, section 1.90).
func (s *Server) UsePriorityCharging(
	ctx context.Context,
	request *pb.UsePriorityChargingRequest,
) (*pb.UsePriorityChargingResponse, error) {
	return send[
		useprioritycharging.Request, useprioritycharging.Response,
	](
		ctx, s.caller, ocpp21j.ActionUsePriorityCharging, request,
		new(pb.UsePriorityChargingResponse),
	)
}
