package data

import (
	"github.com/evcorehq/ocpp/grpc16/internal/pbconv"
	"github.com/evcorehq/ocpp16/chargepoint"
	"github.com/evcorehq/ocpp16/transaction"
	"github.com/evcorehq/ocpp16messages/bootnotification"
	"github.com/evcorehq/ocpp16messages/stoptransaction"
	types "github.com/evcorehq/ocpp16types"
	pb "github.com/evcorehq/ocppapi/ocpp16/data"
	apitypes "github.com/evcorehq/ocppapi/ocpp16/types"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// newChargePoint returns the proto form of a Charge Point.
func newChargePoint(chargePoint chargepoint.ChargePoint) *pb.ChargePoint {
	result := &pb.ChargePoint{
		StationId: string(chargePoint.Identity()),
		RegistrationStatus: apitypes.
			RegistrationStatus_REGISTRATION_STATUS_UNSPECIFIED,
		BootNotification: nil,
		Connectors:       nil,
	}

	if request, booted := chargePoint.LastBoot(); booted {
		result.BootNotification = newBootNotification(request)
		result.RegistrationStatus = registrationStatus(chargePoint)
	}

	for _, connectorId := range chargePoint.Connectors() {
		result.Connectors = append(
			result.Connectors, newConnector(chargePoint, connectorId),
		)
	}

	return result
}

// newBootNotification returns the proto form of a BootNotification.req.
func newBootNotification(request bootnotification.Req) *pb.BootNotification {
	return &pb.BootNotification{
		ChargeBoxSerialNumber: pbconv.OptionalText(
			request.ChargeBoxSerialNumber(),
		),
		ChargePointModel: request.ChargePointModel().Value(),
		ChargePointSerialNumber: pbconv.OptionalText(
			request.ChargePointSerialNumber(),
		),
		ChargePointVendor: request.ChargePointVendor().Value(),
		FirmwareVersion:   pbconv.OptionalText(request.FirmwareVersion()),
		Iccid:             pbconv.OptionalText(request.Iccid()),
		Imsi:              pbconv.OptionalText(request.Imsi()),
		MeterSerialNumber: pbconv.OptionalText(request.MeterSerialNumber()),
		MeterType:         pbconv.OptionalText(request.MeterType()),
	}
}

// newConnector returns what the Charge Point reported last about the
// connector.
func newConnector(
	chargePoint chargepoint.ChargePoint, connectorId types.Integer,
) *pb.Connector {
	result := &pb.Connector{
		ConnectorId:        connectorId.Value(),
		StatusNotification: nil,
		StatusReceivedAt:   nil,
		MeterValue:         nil,
	}

	if report, reported := chargePoint.Status(connectorId); reported {
		result.StatusNotification = pbconv.StatusNotification(report.Request)
		result.StatusReceivedAt = timestamppb.New(report.ReceivedAt)
	}

	if value, reported := chargePoint.LastMeterValue(connectorId); reported {
		result.MeterValue = pbconv.MeterValue(value)
	}

	return result
}

// newTransaction returns the proto form of a transaction.
func newTransaction(found transaction.Transaction) *pb.Transaction {
	result := &pb.Transaction{
		TransactionId: found.TransactionId().Value(),
		StartTransaction: pbconv.StartTransaction(
			found.StartRequest(), found.StartResponse(),
		),
		StopTransaction: nil,
		MeterValue:      pbconv.MeterValues(found.MeterValues()),
	}

	if request, stopped := found.StopRequest(); stopped {
		result.StopTransaction = newStopTransaction(request)
	}

	return result
}

// newStopTransaction returns the proto form of a StopTransaction.req.
func newStopTransaction(request stoptransaction.Req) *pb.StopTransaction {
	return &pb.StopTransaction{
		IdTag:     pbconv.OptionalIdTag(request.IdTag()),
		MeterStop: request.MeterStop().Value(),
		Timestamp: pbconv.Timestamp(request.Timestamp()),
		Reason: pbconv.OptionalProtoValue[apitypes.Reason](
			request.Reason(),
		),
		TransactionData: pbconv.MeterValues(request.TransactionData()),
	}
}

// withoutMeterValues returns listed without its meter values, so that a page
// of transactions stays small.
func withoutMeterValues(listed *pb.Transaction) *pb.Transaction {
	listed.MeterValue = nil

	if stop := listed.GetStopTransaction(); stop != nil {
		stop.TransactionData = nil
	}

	return listed
}

// registrationStatus returns what the Central System answered to the last
// BootNotification.req.
func registrationStatus(
	chargePoint chargepoint.ChargePoint,
) apitypes.RegistrationStatus {
	return pbconv.ProtoValue[apitypes.RegistrationStatus](
		chargePoint.RegistrationStatus(),
	)
}
