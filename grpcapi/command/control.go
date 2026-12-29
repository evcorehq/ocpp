package command

import (
	"context"

	pb "github.com/evcorehq/ocppapi/command"
)

// ChangeAvailability implements [pb.CommandServiceServer].
func (s *Server) ChangeAvailability(
	ctx context.Context,
	request *pb.ChangeAvailabilityRequest,
) (*pb.ChangeAvailabilityResponse, error) {
	return send(ctx, s.sender, request, new(pb.ChangeAvailabilityResponse))
}

// DataTransfer implements [pb.CommandServiceServer].
func (s *Server) DataTransfer(
	ctx context.Context,
	request *pb.DataTransferRequest,
) (*pb.DataTransferResponse, error) {
	return send(ctx, s.sender, request, new(pb.DataTransferResponse))
}

// GetTransactionStatus implements [pb.CommandServiceServer].
func (s *Server) GetTransactionStatus(
	ctx context.Context,
	request *pb.GetTransactionStatusRequest,
) (*pb.GetTransactionStatusResponse, error) {
	return send(ctx, s.sender, request, new(pb.GetTransactionStatusResponse))
}

// RequestBatterySwap implements [pb.CommandServiceServer].
func (s *Server) RequestBatterySwap(
	ctx context.Context,
	request *pb.RequestBatterySwapRequest,
) (*pb.RequestBatterySwapResponse, error) {
	return send(ctx, s.sender, request, new(pb.RequestBatterySwapResponse))
}

// RequestStartTransaction implements [pb.CommandServiceServer].
func (s *Server) RequestStartTransaction(
	ctx context.Context,
	request *pb.RequestStartTransactionRequest,
) (*pb.RequestStartTransactionResponse, error) {
	return send(ctx, s.sender, request, new(pb.RequestStartTransactionResponse))
}

// RequestStopTransaction implements [pb.CommandServiceServer].
func (s *Server) RequestStopTransaction(
	ctx context.Context,
	request *pb.RequestStopTransactionRequest,
) (*pb.RequestStopTransactionResponse, error) {
	return send(ctx, s.sender, request, new(pb.RequestStopTransactionResponse))
}

// Reset implements [pb.CommandServiceServer].
func (s *Server) Reset(
	ctx context.Context,
	request *pb.ResetRequest,
) (*pb.ResetResponse, error) {
	return send(ctx, s.sender, request, new(pb.ResetResponse))
}

// TriggerMessage implements [pb.CommandServiceServer].
func (s *Server) TriggerMessage(
	ctx context.Context,
	request *pb.TriggerMessageRequest,
) (*pb.TriggerMessageResponse, error) {
	return send(ctx, s.sender, request, new(pb.TriggerMessageResponse))
}

// UnlockConnector implements [pb.CommandServiceServer].
func (s *Server) UnlockConnector(
	ctx context.Context,
	request *pb.UnlockConnectorRequest,
) (*pb.UnlockConnectorResponse, error) {
	return send(ctx, s.sender, request, new(pb.UnlockConnectorResponse))
}
