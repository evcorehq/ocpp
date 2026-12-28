package command

import (
	"context"

	"github.com/evcorehq/ocpp201j"
	"github.com/evcorehq/ocpp201messages/clearchargingprofile"
	"github.com/evcorehq/ocpp201messages/getchargingprofiles"
	"github.com/evcorehq/ocpp201messages/getcompositeschedule"
	"github.com/evcorehq/ocpp201messages/setchargingprofile"
	pb "github.com/evcorehq/ocppapi/ocpp201/command"
)

// ClearChargingProfile sends ClearChargingProfileRequest to the Charging
// Station (Messages, section 1.7).
func (s *Server) ClearChargingProfile(
	ctx context.Context,
	request *pb.ClearChargingProfileRequest,
) (*pb.ClearChargingProfileResponse, error) {
	return send[
		clearchargingprofile.Request, clearchargingprofile.Response,
	](
		ctx, s.caller, ocpp201j.ActionClearChargingProfile, request,
		new(pb.ClearChargingProfileResponse),
	)
}

// GetChargingProfiles sends GetChargingProfilesRequest to the Charging
// Station (Messages, section 1.19).
func (s *Server) GetChargingProfiles(
	ctx context.Context,
	request *pb.GetChargingProfilesRequest,
) (*pb.GetChargingProfilesResponse, error) {
	return send[
		getchargingprofiles.Request, getchargingprofiles.Response,
	](
		ctx, s.caller, ocpp201j.ActionGetChargingProfiles, request,
		new(pb.GetChargingProfilesResponse),
	)
}

// GetCompositeSchedule sends GetCompositeScheduleRequest to the Charging
// Station (Messages, section 1.20).
func (s *Server) GetCompositeSchedule(
	ctx context.Context,
	request *pb.GetCompositeScheduleRequest,
) (*pb.GetCompositeScheduleResponse, error) {
	return send[
		getcompositeschedule.Request, getcompositeschedule.Response,
	](
		ctx, s.caller, ocpp201j.ActionGetCompositeSchedule, request,
		new(pb.GetCompositeScheduleResponse),
	)
}

// SetChargingProfile sends SetChargingProfileRequest to the Charging Station
// (Messages, section 1.51).
func (s *Server) SetChargingProfile(
	ctx context.Context,
	request *pb.SetChargingProfileRequest,
) (*pb.SetChargingProfileResponse, error) {
	return send[
		setchargingprofile.Request, setchargingprofile.Response,
	](
		ctx, s.caller, ocpp201j.ActionSetChargingProfile, request,
		new(pb.SetChargingProfileResponse),
	)
}
