package command

import (
	"context"
	"fmt"

	"github.com/evcorehq/ocpp/grpc16/internal/pbconv"
	"github.com/evcorehq/ocpp16messages/clearchargingprofile"
	"github.com/evcorehq/ocpp16messages/getcompositeschedule"
	"github.com/evcorehq/ocpp16messages/setchargingprofile"
	pb "github.com/evcorehq/ocppapi/ocpp16/command"
)

// ClearChargingProfile sends ClearChargingProfile.req (OCPP 1.6, section
// 5.5).
func (s *Server) ClearChargingProfile(
	ctx context.Context,
	req *pb.ClearChargingProfileRequest,
) (*pb.ClearChargingProfileResponse, error) {
	request, err := clearChargingProfileRequest(req)
	if err != nil {
		return nil, invalidArgument(err)
	}

	conf, err := send[clearchargingprofile.Req, clearchargingprofile.Conf](
		ctx, s.caller, req.GetStationId(), request,
	)
	if err != nil {
		return nil, err
	}

	return &pb.ClearChargingProfileResponse{
		Status: pbconv.ProtoValue[pb.ClearChargingProfileStatus](
			conf.Status(), clearChargingProfileStatuses(),
		),
	}, nil
}

// GetCompositeSchedule sends GetCompositeSchedule.req (OCPP 1.6, section
// 5.7).
func (s *Server) GetCompositeSchedule(
	ctx context.Context,
	req *pb.GetCompositeScheduleRequest,
) (*pb.GetCompositeScheduleResponse, error) {
	request, err := getCompositeScheduleRequest(req)
	if err != nil {
		return nil, invalidArgument(err)
	}

	conf, err := send[getcompositeschedule.Req, getcompositeschedule.Conf](
		ctx, s.caller, req.GetStationId(), request,
	)
	if err != nil {
		return nil, err
	}

	return &pb.GetCompositeScheduleResponse{
		Status: pbconv.ProtoValue[pb.GetCompositeScheduleStatus](
			conf.Status(), getCompositeScheduleStatuses(),
		),
		ConnectorId:      pbconv.OptionalInt32(conf.ConnectorId()),
		ScheduleStart:    pbconv.OptionalTimestamp(conf.ScheduleStart()),
		ChargingSchedule: pbconv.ChargingScheduleProto(conf.ChargingSchedule()),
	}, nil
}

// SetChargingProfile sends SetChargingProfile.req (OCPP 1.6, section 5.16).
func (s *Server) SetChargingProfile(
	ctx context.Context,
	req *pb.SetChargingProfileRequest,
) (*pb.SetChargingProfileResponse, error) {
	request, err := setChargingProfileRequest(req)
	if err != nil {
		return nil, invalidArgument(err)
	}

	conf, err := send[setchargingprofile.Req, setchargingprofile.Conf](
		ctx, s.caller, req.GetStationId(), request,
	)
	if err != nil {
		return nil, err
	}

	return &pb.SetChargingProfileResponse{
		Status: pbconv.ProtoValue[pb.ChargingProfileStatus](
			conf.Status(), chargingProfileStatuses(),
		),
	}, nil
}

// clearChargingProfileRequest builds ClearChargingProfile.req (OCPP 1.6,
// section 6.13) from its proto request.
func clearChargingProfileRequest(
	req *pb.ClearChargingProfileRequest,
) (clearchargingprofile.Req, error) {
	profileID, err := pbconv.OptionalInteger("id", req.Id)
	if err != nil {
		return clearchargingprofile.Req{}, err
	}

	connector, err := pbconv.OptionalInteger(connectorIDField, req.ConnectorId)
	if err != nil {
		return clearchargingprofile.Req{}, err
	}

	purpose, err := pbconv.ChargingProfilePurpose(
		"chargingProfilePurpose", req.GetChargingProfilePurpose(),
	)
	if err != nil {
		return clearchargingprofile.Req{}, err
	}

	level, err := pbconv.OptionalInteger("stackLevel", req.StackLevel)
	if err != nil {
		return clearchargingprofile.Req{}, err
	}

	return clearchargingprofile.NewReq(clearchargingprofile.ReqFields{
		Id:                     profileID,
		ConnectorId:            connector,
		ChargingProfilePurpose: purpose,
		StackLevel:             level,
	})
}

// getCompositeScheduleRequest builds GetCompositeSchedule.req (OCPP 1.6,
// section 6.21) from its proto request.
func getCompositeScheduleRequest(
	req *pb.GetCompositeScheduleRequest,
) (getcompositeschedule.Req, error) {
	connector, err := pbconv.Integer(connectorIDField, req.GetConnectorId())
	if err != nil {
		return getcompositeschedule.Req{}, err
	}

	duration, err := pbconv.Integer("duration", req.GetDuration())
	if err != nil {
		return getcompositeschedule.Req{}, err
	}

	unit, err := pbconv.ChargingRateUnit(
		"chargingRateUnit", req.GetChargingRateUnit(),
	)
	if err != nil {
		return getcompositeschedule.Req{}, err
	}

	return getcompositeschedule.NewReq(getcompositeschedule.ReqFields{
		ConnectorId:      connector,
		Duration:         duration,
		ChargingRateUnit: unit,
	})
}

// setChargingProfileRequest builds SetChargingProfile.req (OCPP 1.6, section
// 6.43) from its proto request.
func setChargingProfileRequest(
	req *pb.SetChargingProfileRequest,
) (setchargingprofile.Req, error) {
	const field = "csChargingProfiles"

	connector, err := pbconv.Integer(connectorIDField, req.GetConnectorId())
	if err != nil {
		return setchargingprofile.Req{}, err
	}

	profile, err := pbconv.ChargingProfile(field, req.GetCsChargingProfiles())
	if err != nil {
		return setchargingprofile.Req{}, err
	}

	if profile == nil {
		return setchargingprofile.Req{}, fmt.Errorf(
			"%s: %w", field, pbconv.ErrUnspecified,
		)
	}

	return setchargingprofile.NewReq(setchargingprofile.ReqFields{
		ConnectorId:        connector,
		CsChargingProfiles: *profile,
	})
}
