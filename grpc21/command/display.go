package command

import (
	"context"

	"github.com/evcorehq/ocpp21j"
	"github.com/evcorehq/ocpp21messages/cleardisplaymessage"
	"github.com/evcorehq/ocpp21messages/costupdated"
	"github.com/evcorehq/ocpp21messages/datatransfer"
	"github.com/evcorehq/ocpp21messages/getdisplaymessages"
	"github.com/evcorehq/ocpp21messages/setdisplaymessage"
	pb "github.com/evcorehq/ocppapi/ocpp21/command"
)

// ClearDisplayMessage sends ClearDisplayMessageRequest to the Charging Station
// (Messages, section 1.13).
func (s *Server) ClearDisplayMessage(
	ctx context.Context,
	request *pb.ClearDisplayMessageRequest,
) (*pb.ClearDisplayMessageResponse, error) {
	return send[
		cleardisplaymessage.Request, cleardisplaymessage.Response,
	](
		ctx, s.caller, ocpp21j.ActionClearDisplayMessage, request,
		new(pb.ClearDisplayMessageResponse),
	)
}

// CostUpdated sends CostUpdatedRequest to the Charging Station (Messages,
// section 1.18).
func (s *Server) CostUpdated(
	ctx context.Context,
	request *pb.CostUpdatedRequest,
) (*pb.CostUpdatedResponse, error) {
	return send[costupdated.Request, costupdated.Response](
		ctx, s.caller, ocpp21j.ActionCostUpdated, request,
		new(pb.CostUpdatedResponse),
	)
}

// DataTransfer sends DataTransferRequest to the Charging Station (Messages,
// section 1.20).
func (s *Server) DataTransfer(
	ctx context.Context,
	request *pb.DataTransferRequest,
) (*pb.DataTransferResponse, error) {
	return send[datatransfer.Request, datatransfer.Response](
		ctx, s.caller, ocpp21j.ActionDataTransfer, request,
		new(pb.DataTransferResponse),
	)
}

// GetDisplayMessages sends GetDisplayMessagesRequest to the Charging Station
// (Messages, section 1.30).
func (s *Server) GetDisplayMessages(
	ctx context.Context,
	request *pb.GetDisplayMessagesRequest,
) (*pb.GetDisplayMessagesResponse, error) {
	return send[getdisplaymessages.Request, getdisplaymessages.Response](
		ctx, s.caller, ocpp21j.ActionGetDisplayMessages, request,
		new(pb.GetDisplayMessagesResponse),
	)
}

// SetDisplayMessage sends SetDisplayMessageRequest to the Charging Station
// (Messages, section 1.76).
func (s *Server) SetDisplayMessage(
	ctx context.Context,
	request *pb.SetDisplayMessageRequest,
) (*pb.SetDisplayMessageResponse, error) {
	return send[setdisplaymessage.Request, setdisplaymessage.Response](
		ctx, s.caller, ocpp21j.ActionSetDisplayMessage, request,
		new(pb.SetDisplayMessageResponse),
	)
}
