package events

import (
	"errors"
	"fmt"

	"github.com/evcorehq/ocpp/grpc16/internal/pbconv"
	"github.com/evcorehq/ocpp16/chargepoint"
	domain "github.com/evcorehq/ocpp16/events"
	"github.com/evcorehq/ocpp16/transaction"
	"github.com/evcorehq/ocpp16messages/metervalues"
	"github.com/evcorehq/ocppapi/events"
	pb "github.com/evcorehq/ocppapi/ocpp16/events"
	"github.com/evcorehq/ocppapi/ocpp16/types"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// ErrUnknownEvent is returned by [NewEvent] for an event that the Events API
// has no message for.
var ErrUnknownEvent = errors.New("events: unknown event")

// NewEvent returns the proto form of a saved domain event. The event id
// stays empty: the store gives it.
//
// It returns an error that wraps [ErrUnknownEvent] when the event is not one
// of packages chargepoint and transaction.
func NewEvent(record domain.Record) (*events.Event, error) {
	message := chargePointEvent(record.Event)
	if message == nil {
		message = progressEvent(record.Event)
	}

	if message == nil {
		message = transactionEvent(record.Event)
	}

	if message == nil {
		return nil, fmt.Errorf("%w: %T", ErrUnknownEvent, record.Event)
	}

	message.ReceivedAt = timestamppb.New(record.ReceivedAt)

	return message, nil
}

// chargePointEvent returns the proto form of an event of package
// chargepoint, or nil for any other event.
func chargePointEvent(event domain.Event) *events.Event {
	switch event := event.(type) {
	case chargepoint.Connected:
		return connected(event)
	case chargepoint.Disconnected:
		return disconnected(event)
	case chargepoint.CallRefused:
		return callRefused(event)
	case chargepoint.Booted:
		return bootNotification(event)
	case chargepoint.StatusReported:
		return statusNotification(event)
	case chargepoint.MeterValuesRecorded:
		return meterValues(event.Identity, event.Request)
	case chargepoint.DataTransferred:
		return dataTransfer(event)
	default:
		return nil
	}
}

// transactionEvent returns the proto form of an event of package
// transaction, or nil for any other event.
func transactionEvent(event domain.Event) *events.Event {
	switch event := event.(type) {
	case transaction.Started:
		return startTransaction(event)
	case transaction.MeterValuesRecorded:
		return meterValues(event.ChargePoint, event.Request)
	case transaction.Stopped:
		return stopTransaction(event)
	default:
		return nil
	}
}

// wrap returns an event of the Charge Point, without its time.
func wrap(identity chargepoint.Identity, body *pb.Event) *events.Event {
	return &events.Event{
		EventId:    "",
		StationId:  string(identity),
		ReceivedAt: nil,
		Body:       &events.Event_Ocpp16{Ocpp16: body},
	}
}

func connected(event chargepoint.Connected) *events.Event {
	return wrap(
		event.Identity,
		&pb.Event{Body: &pb.Event_Connected{Connected: &pb.Connected{
			Subprotocol: event.Subprotocol,
		}}},
	)
}

func disconnected(event chargepoint.Disconnected) *events.Event {
	return wrap(
		event.Identity,
		&pb.Event{Body: &pb.Event_Disconnected{Disconnected: &pb.Disconnected{
			Code:   uint32(event.Code),
			Reason: event.Reason,
		}}},
	)
}

func callRefused(event chargepoint.CallRefused) *events.Event {
	return wrap(
		event.Identity,
		&pb.Event{Body: &pb.Event_CallRefused{CallRefused: &pb.CallRefused{
			Action:           event.Action,
			UniqueId:         event.UniqueId,
			ErrorCode:        event.ErrorCode,
			ErrorDescription: event.ErrorDescription,
			Payload:          string(event.Payload),
		}}},
	)
}

func bootNotification(event chargepoint.Booted) *events.Event {
	request := event.Request

	return wrap(event.Identity, &pb.Event{Body: &pb.Event_BootNotification{
		BootNotification: &pb.BootNotification{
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
			MeterSerialNumber: pbconv.OptionalText(
				request.MeterSerialNumber(),
			),
			MeterType: pbconv.OptionalText(request.MeterType()),
			Status: pbconv.ProtoValue[types.RegistrationStatus](
				event.Response.Status(),
			),
			Interval: event.Response.Interval().Value(),
		},
	}})
}

func statusNotification(event chargepoint.StatusReported) *events.Event {
	return wrap(
		event.Identity,
		&pb.Event{Body: &pb.Event_StatusNotification{
			StatusNotification: pbconv.StatusNotification(event.Request),
		}},
	)
}

func meterValues(
	identity chargepoint.Identity,
	request metervalues.Req,
) *events.Event {
	return wrap(
		identity,
		&pb.Event{Body: &pb.Event_MeterValues{MeterValues: &pb.MeterValues{
			ConnectorId:   request.ConnectorId().Value(),
			TransactionId: pbconv.OptionalInt32(request.TransactionId()),
			MeterValue:    pbconv.MeterValues(request.MeterValue()),
		}}},
	)
}

func dataTransfer(event chargepoint.DataTransferred) *events.Event {
	return wrap(
		event.Identity,
		&pb.Event{Body: &pb.Event_DataTransfer{DataTransfer: &pb.DataTransfer{
			VendorId:  event.Request.VendorId().Value(),
			MessageId: pbconv.OptionalText(event.Request.MessageId()),
			Data:      event.Request.Data(),
			Status: pbconv.ProtoValue[types.DataTransferStatus](
				event.Response.Status(),
			),
			ResponseData: event.Response.Data(),
		}}},
	)
}

func startTransaction(event transaction.Started) *events.Event {
	return wrap(
		event.ChargePoint,
		&pb.Event{Body: &pb.Event_StartTransaction{
			StartTransaction: pbconv.StartTransaction(
				event.Request, event.Response,
			),
		}},
	)
}

func stopTransaction(event transaction.Stopped) *events.Event {
	request := event.Request

	return wrap(
		event.ChargePoint,
		&pb.Event{Body: &pb.Event_StopTransaction{
			StopTransaction: &pb.StopTransaction{
				IdTag:         pbconv.OptionalIdTag(request.IdTag()),
				MeterStop:     request.MeterStop().Value(),
				Timestamp:     pbconv.Timestamp(request.Timestamp()),
				TransactionId: request.TransactionId().Value(),
				Reason: pbconv.OptionalProtoValue[types.Reason](
					request.Reason(),
				),
				TransactionData: pbconv.MeterValues(request.TransactionData()),
				IdTagInfo: pbconv.IdTagInfoProto(
					event.Response.IdTagInfo(),
				),
			},
		}},
	)
}
