package command

import (
	"context"

	"github.com/evcorehq/ocpp21j"
	"github.com/evcorehq/ocpp21messages/adjustperiodiceventstream"
	"github.com/evcorehq/ocpp21messages/getperiodiceventstream"
	pb "github.com/evcorehq/ocppapi/ocpp21/command"
)

// AdjustPeriodicEventStream sends AdjustPeriodicEventStreamRequest to the
// Charging Station (Messages, section 1.1).
func (s *Server) AdjustPeriodicEventStream(
	ctx context.Context,
	request *pb.AdjustPeriodicEventStreamRequest,
) (*pb.AdjustPeriodicEventStreamResponse, error) {
	return send[
		adjustperiodiceventstream.Request, adjustperiodiceventstream.Response,
	](
		ctx, s.caller, ocpp21j.ActionAdjustPeriodicEventStream, request,
		new(pb.AdjustPeriodicEventStreamResponse),
	)
}

// GetPeriodicEventStream sends GetPeriodicEventStreamRequest to the Charging
// Station (Messages, section 1.35).
func (s *Server) GetPeriodicEventStream(
	ctx context.Context,
	request *pb.GetPeriodicEventStreamRequest,
) (*pb.GetPeriodicEventStreamResponse, error) {
	return send[
		getperiodiceventstream.Request, getperiodiceventstream.Response,
	](
		ctx, s.caller, ocpp21j.ActionGetPeriodicEventStream, request,
		new(pb.GetPeriodicEventStreamResponse),
	)
}
