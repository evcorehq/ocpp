package command

import (
	"context"

	"github.com/evcorehq/ocpp21j"
	"github.com/evcorehq/ocpp21messages/cleardercontrol"
	"github.com/evcorehq/ocpp21messages/getdercontrol"
	"github.com/evcorehq/ocpp21messages/setdercontrol"
	pb "github.com/evcorehq/ocppapi/ocpp21/command"
	"github.com/evcorehq/ocppapi/ocpp21/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// msgDefaultOnly says why a scheduled control of a type that has none is
// refused.
const msgDefaultOnly = "isDefault: must be true for EnterService and " +
	"Gradients (R04.FR.14)"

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
// false, the server answers InvalidArgument and sends nothing (R04.FR.14).
func (s *Server) SetDERControl(
	ctx context.Context,
	request *pb.SetDERControlRequest,
) (*pb.SetDERControlResponse, error) {
	if !request.GetIsDefault() && defaultOnly(request.GetControlType()) {
		return nil, status.Error(codes.InvalidArgument, msgDefaultOnly)
	}

	return send[
		setdercontrol.Request, setdercontrol.Response,
	](
		ctx, s.caller, ocpp21j.ActionSetDERControl, request,
		new(pb.SetDERControlResponse),
	)
}

// defaultOnly reports whether controls of the type exist only as default
// controls (R04.FR.14).
func defaultOnly(controlType types.DERControlEnumType) bool {
	return controlType ==
		types.DERControlEnumType_DER_CONTROL_ENUM_TYPE_ENTER_SERVICE ||
		controlType ==
			types.DERControlEnumType_DER_CONTROL_ENUM_TYPE_GRADIENTS
}
