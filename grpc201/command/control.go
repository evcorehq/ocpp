package command

import (
	"context"

	"github.com/evcorehq/ocpp201j"
	"github.com/evcorehq/ocpp201messages/changeavailability"
	"github.com/evcorehq/ocpp201messages/gettransactionstatus"
	"github.com/evcorehq/ocpp201messages/requeststarttransaction"
	"github.com/evcorehq/ocpp201messages/requeststoptransaction"
	"github.com/evcorehq/ocpp201messages/triggermessage"
	"github.com/evcorehq/ocpp201messages/unlockconnector"
	pb "github.com/evcorehq/ocppapi/ocpp201/command"
)

// ChangeAvailability sends ChangeAvailabilityRequest to the Charging Station
// (Messages, section 1.5).
func (s *Server) ChangeAvailability(
	ctx context.Context,
	request *pb.ChangeAvailabilityRequest,
) (*pb.ChangeAvailabilityResponse, error) {
	return send[changeavailability.Request, changeavailability.Response](
		ctx, s.caller, ocpp201j.ActionChangeAvailability, request,
		new(pb.ChangeAvailabilityResponse),
	)
}

// GetTransactionStatus sends GetTransactionStatusRequest to the Charging
// Station (Messages, section 1.27).
func (s *Server) GetTransactionStatus(
	ctx context.Context,
	request *pb.GetTransactionStatusRequest,
) (*pb.GetTransactionStatusResponse, error) {
	return send[
		gettransactionstatus.Request, gettransactionstatus.Response,
	](
		ctx, s.caller, ocpp201j.ActionGetTransactionStatus, request,
		new(pb.GetTransactionStatusResponse),
	)
}

// RequestStartTransaction sends RequestStartTransactionRequest to the Charging
// Station (Messages, section 1.44).
func (s *Server) RequestStartTransaction(
	ctx context.Context,
	request *pb.RequestStartTransactionRequest,
) (*pb.RequestStartTransactionResponse, error) {
	return send[
		requeststarttransaction.Request, requeststarttransaction.Response,
	](
		ctx, s.caller, ocpp201j.ActionRequestStartTransaction, request,
		new(pb.RequestStartTransactionResponse),
	)
}

// RequestStopTransaction sends RequestStopTransactionRequest to the Charging
// Station (Messages, section 1.45).
func (s *Server) RequestStopTransaction(
	ctx context.Context,
	request *pb.RequestStopTransactionRequest,
) (*pb.RequestStopTransactionResponse, error) {
	return send[
		requeststoptransaction.Request, requeststoptransaction.Response,
	](
		ctx, s.caller, ocpp201j.ActionRequestStopTransaction, request,
		new(pb.RequestStopTransactionResponse),
	)
}

// TriggerMessage sends TriggerMessageRequest to the Charging Station
// (Messages, section 1.61).
func (s *Server) TriggerMessage(
	ctx context.Context,
	request *pb.TriggerMessageRequest,
) (*pb.TriggerMessageResponse, error) {
	return send[triggermessage.Request, triggermessage.Response](
		ctx, s.caller, ocpp201j.ActionTriggerMessage, request,
		new(pb.TriggerMessageResponse),
	)
}

// UnlockConnector sends UnlockConnectorRequest to the Charging Station
// (Messages, section 1.62).
func (s *Server) UnlockConnector(
	ctx context.Context,
	request *pb.UnlockConnectorRequest,
) (*pb.UnlockConnectorResponse, error) {
	return send[unlockconnector.Request, unlockconnector.Response](
		ctx, s.caller, ocpp201j.ActionUnlockConnector, request,
		new(pb.UnlockConnectorResponse),
	)
}
