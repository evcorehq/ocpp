package command

import (
	"context"

	"github.com/evcorehq/ocpp21j"
	"github.com/evcorehq/ocpp21messages/requestbatteryswap"
	pb "github.com/evcorehq/ocppapi/ocpp21/command"
)

// RequestBatterySwap sends RequestBatterySwapRequest to the Charging Station
// (Messages, section 1.65).
func (s *Server) RequestBatterySwap(
	ctx context.Context,
	request *pb.RequestBatterySwapRequest,
) (*pb.RequestBatterySwapResponse, error) {
	return send[
		requestbatteryswap.Request, requestbatteryswap.Response,
	](
		ctx, s.caller, ocpp21j.ActionRequestBatterySwap, request,
		new(pb.RequestBatterySwapResponse),
	)
}
