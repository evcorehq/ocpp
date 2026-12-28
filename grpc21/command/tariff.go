package command

import (
	"context"

	"github.com/evcorehq/ocpp21j"
	"github.com/evcorehq/ocpp21messages/changetransactiontariff"
	"github.com/evcorehq/ocpp21messages/cleartariffs"
	"github.com/evcorehq/ocpp21messages/gettariffs"
	"github.com/evcorehq/ocpp21messages/setdefaulttariff"
	pb "github.com/evcorehq/ocppapi/ocpp21/command"
)

// ChangeTransactionTariff sends ChangeTransactionTariffRequest to the
// Charging Station (Messages, section 1.9).
func (s *Server) ChangeTransactionTariff(
	ctx context.Context,
	request *pb.ChangeTransactionTariffRequest,
) (*pb.ChangeTransactionTariffResponse, error) {
	return send[
		changetransactiontariff.Request, changetransactiontariff.Response,
	](
		ctx, s.caller, ocpp21j.ActionChangeTransactionTariff, request,
		new(pb.ChangeTransactionTariffResponse),
	)
}

// ClearTariffs sends ClearTariffsRequest to the Charging Station (Messages,
// section 1.15).
func (s *Server) ClearTariffs(
	ctx context.Context,
	request *pb.ClearTariffsRequest,
) (*pb.ClearTariffsResponse, error) {
	return send[
		cleartariffs.Request, cleartariffs.Response,
	](
		ctx, s.caller, ocpp21j.ActionClearTariffs, request,
		new(pb.ClearTariffsResponse),
	)
}

// GetTariffs sends GetTariffsRequest to the Charging Station (Messages,
// section 1.37).
func (s *Server) GetTariffs(
	ctx context.Context,
	request *pb.GetTariffsRequest,
) (*pb.GetTariffsResponse, error) {
	return send[
		gettariffs.Request, gettariffs.Response,
	](
		ctx, s.caller, ocpp21j.ActionGetTariffs, request,
		new(pb.GetTariffsResponse),
	)
}

// SetDefaultTariff sends SetDefaultTariffRequest to the Charging Station
// (Messages, section 1.74).
func (s *Server) SetDefaultTariff(
	ctx context.Context,
	request *pb.SetDefaultTariffRequest,
) (*pb.SetDefaultTariffResponse, error) {
	return send[
		setdefaulttariff.Request, setdefaulttariff.Response,
	](
		ctx, s.caller, ocpp21j.ActionSetDefaultTariff, request,
		new(pb.SetDefaultTariffResponse),
	)
}
