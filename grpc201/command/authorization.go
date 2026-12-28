package command

import (
	"context"

	"github.com/evcorehq/ocpp201j"
	"github.com/evcorehq/ocpp201messages/cancelreservation"
	"github.com/evcorehq/ocpp201messages/clearcache"
	"github.com/evcorehq/ocpp201messages/getlocallistversion"
	"github.com/evcorehq/ocpp201messages/reservenow"
	"github.com/evcorehq/ocpp201messages/sendlocallist"
	pb "github.com/evcorehq/ocppapi/ocpp201/command"
)

// CancelReservation sends CancelReservationRequest to the Charging Station
// (Messages, section 1.3).
func (s *Server) CancelReservation(
	ctx context.Context,
	request *pb.CancelReservationRequest,
) (*pb.CancelReservationResponse, error) {
	return send[cancelreservation.Request, cancelreservation.Response](
		ctx, s.caller, ocpp201j.ActionCancelReservation, request,
		new(pb.CancelReservationResponse),
	)
}

// ClearCache sends ClearCacheRequest to the Charging Station (Messages,
// section 1.6).
func (s *Server) ClearCache(
	ctx context.Context,
	request *pb.ClearCacheRequest,
) (*pb.ClearCacheResponse, error) {
	return send[clearcache.Request, clearcache.Response](
		ctx, s.caller, ocpp201j.ActionClearCache, request,
		new(pb.ClearCacheResponse),
	)
}

// GetLocalListVersion sends GetLocalListVersionRequest to the Charging Station
// (Messages, section 1.23).
func (s *Server) GetLocalListVersion(
	ctx context.Context,
	request *pb.GetLocalListVersionRequest,
) (*pb.GetLocalListVersionResponse, error) {
	return send[
		getlocallistversion.Request, getlocallistversion.Response,
	](
		ctx, s.caller, ocpp201j.ActionGetLocalListVersion, request,
		new(pb.GetLocalListVersionResponse),
	)
}

// ReserveNow sends ReserveNowRequest to the Charging Station (Messages,
// section 1.47).
func (s *Server) ReserveNow(
	ctx context.Context,
	request *pb.ReserveNowRequest,
) (*pb.ReserveNowResponse, error) {
	return send[reservenow.Request, reservenow.Response](
		ctx, s.caller, ocpp201j.ActionReserveNow, request,
		new(pb.ReserveNowResponse),
	)
}

// SendLocalList sends SendLocalListRequest to the Charging Station (Messages,
// section 1.50).
func (s *Server) SendLocalList(
	ctx context.Context,
	request *pb.SendLocalListRequest,
) (*pb.SendLocalListResponse, error) {
	return send[sendlocallist.Request, sendlocallist.Response](
		ctx, s.caller, ocpp201j.ActionSendLocalList, request,
		new(pb.SendLocalListResponse),
	)
}
