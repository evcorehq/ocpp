package command

import (
	"context"

	pb "github.com/evcorehq/ocppapi/command"
)

// ChangeTransactionTariff implements [pb.CommandServiceServer].
func (s *Server) ChangeTransactionTariff(
	ctx context.Context,
	request *pb.ChangeTransactionTariffRequest,
) (*pb.ChangeTransactionTariffResponse, error) {
	return send(ctx, s.sender, request, new(pb.ChangeTransactionTariffResponse))
}

// ClearTariffs implements [pb.CommandServiceServer].
func (s *Server) ClearTariffs(
	ctx context.Context,
	request *pb.ClearTariffsRequest,
) (*pb.ClearTariffsResponse, error) {
	return send(ctx, s.sender, request, new(pb.ClearTariffsResponse))
}

// CostUpdated implements [pb.CommandServiceServer].
func (s *Server) CostUpdated(
	ctx context.Context,
	request *pb.CostUpdatedRequest,
) (*pb.CostUpdatedResponse, error) {
	return send(ctx, s.sender, request, new(pb.CostUpdatedResponse))
}

// GetTariffs implements [pb.CommandServiceServer].
func (s *Server) GetTariffs(
	ctx context.Context,
	request *pb.GetTariffsRequest,
) (*pb.GetTariffsResponse, error) {
	return send(ctx, s.sender, request, new(pb.GetTariffsResponse))
}

// NotifyWebPaymentStarted implements [pb.CommandServiceServer].
func (s *Server) NotifyWebPaymentStarted(
	ctx context.Context,
	request *pb.NotifyWebPaymentStartedRequest,
) (*pb.NotifyWebPaymentStartedResponse, error) {
	return send(ctx, s.sender, request, new(pb.NotifyWebPaymentStartedResponse))
}

// SetDefaultTariff implements [pb.CommandServiceServer].
func (s *Server) SetDefaultTariff(
	ctx context.Context,
	request *pb.SetDefaultTariffRequest,
) (*pb.SetDefaultTariffResponse, error) {
	return send(ctx, s.sender, request, new(pb.SetDefaultTariffResponse))
}
