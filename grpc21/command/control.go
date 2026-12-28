package command

import (
	"context"

	"github.com/evcorehq/ocpp21j"
	"github.com/evcorehq/ocpp21messages/changeavailability"
	"github.com/evcorehq/ocpp21messages/gettransactionstatus"
	"github.com/evcorehq/ocpp21messages/requeststarttransaction"
	"github.com/evcorehq/ocpp21messages/requeststoptransaction"
	"github.com/evcorehq/ocpp21messages/triggermessage"
	"github.com/evcorehq/ocpp21messages/unlockconnector"
	pb "github.com/evcorehq/ocppapi/ocpp21/command"
)

// ChangeAvailability sends ChangeAvailabilityRequest to the Charging Station
// (Messages, section 1.8).
func (s *Server) ChangeAvailability(
	ctx context.Context,
	request *pb.ChangeAvailabilityRequest,
) (*pb.ChangeAvailabilityResponse, error) {
	return send[changeavailability.Request, changeavailability.Response](
		ctx, s.caller, ocpp21j.ActionChangeAvailability, request,
		new(pb.ChangeAvailabilityResponse),
	)
}

// GetTransactionStatus sends GetTransactionStatusRequest to the Charging
// Station (Messages, section 1.38).
func (s *Server) GetTransactionStatus(
	ctx context.Context,
	request *pb.GetTransactionStatusRequest,
) (*pb.GetTransactionStatusResponse, error) {
	return send[
		gettransactionstatus.Request, gettransactionstatus.Response,
	](
		ctx, s.caller, ocpp21j.ActionGetTransactionStatus, request,
		new(pb.GetTransactionStatusResponse),
	)
}

// RequestStartTransaction sends RequestStartTransactionRequest to the Charging
// Station (Messages, section 1.66).
func (s *Server) RequestStartTransaction(
	ctx context.Context,
	request *pb.RequestStartTransactionRequest,
) (*pb.RequestStartTransactionResponse, error) {
	return send[
		requeststarttransaction.Request, requeststarttransaction.Response,
	](
		ctx, s.caller, ocpp21j.ActionRequestStartTransaction, request,
		new(pb.RequestStartTransactionResponse),
	)
}

// RequestStopTransaction sends RequestStopTransactionRequest to the Charging
// Station (Messages, section 1.67).
func (s *Server) RequestStopTransaction(
	ctx context.Context,
	request *pb.RequestStopTransactionRequest,
) (*pb.RequestStopTransactionResponse, error) {
	return send[
		requeststoptransaction.Request, requeststoptransaction.Response,
	](
		ctx, s.caller, ocpp21j.ActionRequestStopTransaction, request,
		new(pb.RequestStopTransactionResponse),
	)
}

// TriggerMessage sends TriggerMessageRequest to the Charging Station
// (Messages, section 1.85).
func (s *Server) TriggerMessage(
	ctx context.Context,
	request *pb.TriggerMessageRequest,
) (*pb.TriggerMessageResponse, error) {
	return send[triggermessage.Request, triggermessage.Response](
		ctx, s.caller, ocpp21j.ActionTriggerMessage, request,
		new(pb.TriggerMessageResponse),
	)
}

// UnlockConnector sends UnlockConnectorRequest to the Charging Station
// (Messages, section 1.86).
func (s *Server) UnlockConnector(
	ctx context.Context,
	request *pb.UnlockConnectorRequest,
) (*pb.UnlockConnectorResponse, error) {
	return send[unlockconnector.Request, unlockconnector.Response](
		ctx, s.caller, ocpp21j.ActionUnlockConnector, request,
		new(pb.UnlockConnectorResponse),
	)
}
