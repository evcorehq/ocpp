package command

import (
	"context"

	"github.com/evcorehq/ocpp201j"
	"github.com/evcorehq/ocpp201messages/cleardisplaymessage"
	"github.com/evcorehq/ocpp201messages/costupdated"
	"github.com/evcorehq/ocpp201messages/datatransfer"
	"github.com/evcorehq/ocpp201messages/getdisplaymessages"
	"github.com/evcorehq/ocpp201messages/setdisplaymessage"
	pb "github.com/evcorehq/ocppapi/ocpp201/command"
)

// ClearDisplayMessage sends ClearDisplayMessageRequest to the Charging Station
// (Messages, section 1.8).
func (s *Server) ClearDisplayMessage(
	ctx context.Context,
	request *pb.ClearDisplayMessageRequest,
) (*pb.ClearDisplayMessageResponse, error) {
	return send[
		cleardisplaymessage.Request, cleardisplaymessage.Response,
	](
		ctx, s.caller, ocpp201j.ActionClearDisplayMessage, request,
		new(pb.ClearDisplayMessageResponse),
	)
}

// CostUpdated sends CostUpdatedRequest to the Charging Station (Messages,
// section 1.11).
func (s *Server) CostUpdated(
	ctx context.Context,
	request *pb.CostUpdatedRequest,
) (*pb.CostUpdatedResponse, error) {
	return send[costupdated.Request, costupdated.Response](
		ctx, s.caller, ocpp201j.ActionCostUpdated, request,
		new(pb.CostUpdatedResponse),
	)
}

// DataTransfer sends DataTransferRequest to the Charging Station (Messages,
// section 1.13).
func (s *Server) DataTransfer(
	ctx context.Context,
	request *pb.DataTransferRequest,
) (*pb.DataTransferResponse, error) {
	return send[datatransfer.Request, datatransfer.Response](
		ctx, s.caller, ocpp201j.ActionDataTransfer, request,
		new(pb.DataTransferResponse),
	)
}

// GetDisplayMessages sends GetDisplayMessagesRequest to the Charging Station
// (Messages, section 1.21).
func (s *Server) GetDisplayMessages(
	ctx context.Context,
	request *pb.GetDisplayMessagesRequest,
) (*pb.GetDisplayMessagesResponse, error) {
	return send[getdisplaymessages.Request, getdisplaymessages.Response](
		ctx, s.caller, ocpp201j.ActionGetDisplayMessages, request,
		new(pb.GetDisplayMessagesResponse),
	)
}

// SetDisplayMessage sends SetDisplayMessageRequest to the Charging Station
// (Messages, section 1.52).
func (s *Server) SetDisplayMessage(
	ctx context.Context,
	request *pb.SetDisplayMessageRequest,
) (*pb.SetDisplayMessageResponse, error) {
	return send[setdisplaymessage.Request, setdisplaymessage.Response](
		ctx, s.caller, ocpp201j.ActionSetDisplayMessage, request,
		new(pb.SetDisplayMessageResponse),
	)
}
