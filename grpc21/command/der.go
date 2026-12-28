package command

import (
	"context"

	"github.com/evcorehq/ocpp21j"
	"github.com/evcorehq/ocpp21messages/cleardercontrol"
	"github.com/evcorehq/ocpp21messages/getdercontrol"
	"github.com/evcorehq/ocpp21messages/setdercontrol"
	pb "github.com/evcorehq/ocppapi/ocpp21/command"
)

// ClearDERControl sends ClearDERControlRequest to the Charging Station
// (Messages, section 1.12).
func (s *Server) ClearDERControl(
	ctx context.Context,
	request *pb.ClearDERControlRequest,
) (*pb.ClearDERControlResponse, error) {
	return send[
		cleardercontrol.Request, cleardercontrol.Response,
	](
		ctx, s.caller, ocpp21j.ActionClearDERControl, request,
		new(pb.ClearDERControlResponse),
	)
}

// GetDERControl sends GetDERControlRequest to the Charging Station
// (Messages, section 1.29).
func (s *Server) GetDERControl(
	ctx context.Context,
	request *pb.GetDERControlRequest,
) (*pb.GetDERControlResponse, error) {
	return send[
		getdercontrol.Request, getdercontrol.Response,
	](
		ctx, s.caller, ocpp21j.ActionGetDERControl, request,
		new(pb.GetDERControlResponse),
	)
}

// SetDERControl sends SetDERControlRequest to the Charging Station
// (Messages, section 1.75).
//
// EnterService and Gradients exist only as default controls. With isDefault
// false, the Caller returns [ErrInvalidCall] (R04.FR.14).
func (s *Server) SetDERControl(
	ctx context.Context,
	request *pb.SetDERControlRequest,
) (*pb.SetDERControlResponse, error) {
	return send[
		setdercontrol.Request, setdercontrol.Response,
	](
		ctx, s.caller, ocpp21j.ActionSetDERControl, request,
		new(pb.SetDERControlResponse),
	)
}
