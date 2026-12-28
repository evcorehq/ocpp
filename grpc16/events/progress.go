package events

import (
	"github.com/evcorehq/ocpp/grpc16/internal/pbconv"
	"github.com/evcorehq/ocpp16/chargepoint"
	domain "github.com/evcorehq/ocpp16/events"
	pb "github.com/evcorehq/ocppapi/ocpp16/events"
)

// progressEvent returns the proto form of an event of package chargepoint
// that reports a diagnostics or log upload, a firmware update or a security
// event, or nil for any other event.
func progressEvent(event domain.Event) *pb.Event {
	switch event := event.(type) {
	case chargepoint.DiagnosticsStatusReported:
		return diagnosticsStatus(event)
	case chargepoint.FirmwareStatusReported:
		return firmwareStatus(event)
	case chargepoint.LogStatusReported:
		return logStatus(event)
	case chargepoint.SecurityEventReported:
		return securityEvent(event)
	case chargepoint.SignedFirmwareStatusReported:
		return signedFirmwareStatus(event)
	default:
		return nil
	}
}

func diagnosticsStatus(event chargepoint.DiagnosticsStatusReported) *pb.Event {
	message := newMessage(event.Identity)
	message.Body = &pb.Event_DiagnosticsStatusNotification{
		DiagnosticsStatusNotification: &pb.DiagnosticsStatusNotification{
			Status: pbconv.ProtoValue[pb.DiagnosticsStatus](
				event.Request.Status(), diagnosticsStatuses(),
			),
		},
	}

	return message
}

func firmwareStatus(event chargepoint.FirmwareStatusReported) *pb.Event {
	message := newMessage(event.Identity)
	message.Body = &pb.Event_FirmwareStatusNotification{
		FirmwareStatusNotification: &pb.FirmwareStatusNotification{
			Status: pbconv.ProtoValue[pb.FirmwareStatus](
				event.Request.Status(), firmwareStatuses(),
			),
		},
	}

	return message
}

func logStatus(event chargepoint.LogStatusReported) *pb.Event {
	message := newMessage(event.Identity)
	message.Body = &pb.Event_LogStatusNotification{
		LogStatusNotification: &pb.LogStatusNotification{
			Status: pbconv.ProtoValue[pb.UploadLogStatusEnumType](
				event.Request.Status(), uploadLogStatuses(),
			),
			RequestId: pbconv.OptionalInt32(event.Request.RequestId()),
		},
	}

	return message
}

func securityEvent(event chargepoint.SecurityEventReported) *pb.Event {
	message := newMessage(event.Identity)
	message.Body = &pb.Event_SecurityEventNotification{
		SecurityEventNotification: &pb.SecurityEventNotification{
			Type:      event.Request.Type(),
			Timestamp: pbconv.Timestamp(event.Request.Timestamp()),
			TechInfo:  event.Request.TechInfo(),
		},
	}

	return message
}

func signedFirmwareStatus(
	event chargepoint.SignedFirmwareStatusReported,
) *pb.Event {
	message := newMessage(event.Identity)
	message.Body = &pb.Event_SignedFirmwareStatusNotification{
		SignedFirmwareStatusNotification: &pb.SignedFirmwareStatusNotification{
			Status: pbconv.ProtoValue[pb.FirmwareStatusEnumType](
				event.Request.Status(), signedFirmwareStatuses(),
			),
			RequestId: pbconv.OptionalInt32(event.Request.RequestId()),
		},
	}

	return message
}
