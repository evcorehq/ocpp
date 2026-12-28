package command

import (
	"context"

	"github.com/evcorehq/ocpp21j"
	"github.com/evcorehq/ocpp21messages/cancelreservation"
	"github.com/evcorehq/ocpp21messages/clearcache"
	"github.com/evcorehq/ocpp21messages/getlocallistversion"
	"github.com/evcorehq/ocpp21messages/reservenow"
	"github.com/evcorehq/ocpp21messages/sendlocallist"
	pb "github.com/evcorehq/ocppapi/ocpp21/command"
)

// CancelReservation sends CancelReservationRequest to the Charging Station
// (Messages, section 1.6).
func (s *Server) CancelReservation(
	ctx context.Context,
	request *pb.CancelReservationRequest,
) (*pb.CancelReservationResponse, error) {
	return send[cancelreservation.Request, cancelreservation.Response](
		ctx, s.caller, ocpp21j.ActionCancelReservation, request,
		new(pb.CancelReservationResponse),
	)
}

// ClearCache sends ClearCacheRequest to the Charging Station (Messages,
// section 1.10).
func (s *Server) ClearCache(
	ctx context.Context,
	request *pb.ClearCacheRequest,
) (*pb.ClearCacheResponse, error) {
	return send[clearcache.Request, clearcache.Response](
		ctx, s.caller, ocpp21j.ActionClearCache, request,
		new(pb.ClearCacheResponse),
	)
}

// GetLocalListVersion sends GetLocalListVersionRequest to the Charging Station
// (Messages, section 1.32).
func (s *Server) GetLocalListVersion(
	ctx context.Context,
	request *pb.GetLocalListVersionRequest,
) (*pb.GetLocalListVersionResponse, error) {
	return send[
		getlocallistversion.Request, getlocallistversion.Response,
	](
		ctx, s.caller, ocpp21j.ActionGetLocalListVersion, request,
		new(pb.GetLocalListVersionResponse),
	)
}

// ReserveNow sends ReserveNowRequest to the Charging Station (Messages,
// section 1.69).
func (s *Server) ReserveNow(
	ctx context.Context,
	request *pb.ReserveNowRequest,
) (*pb.ReserveNowResponse, error) {
	return send[reservenow.Request, reservenow.Response](
		ctx, s.caller, ocpp21j.ActionReserveNow, request,
		new(pb.ReserveNowResponse),
	)
}

// SendLocalList sends SendLocalListRequest to the Charging Station (Messages,
// section 1.72).
func (s *Server) SendLocalList(
	ctx context.Context,
	request *pb.SendLocalListRequest,
) (*pb.SendLocalListResponse, error) {
	return send[sendlocallist.Request, sendlocallist.Response](
		ctx, s.caller, ocpp21j.ActionSendLocalList, request,
		new(pb.SendLocalListResponse),
	)
}
