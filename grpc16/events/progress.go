package events

import (
	"github.com/evcorehq/ocpp/grpc16/internal/pbconv"
	"github.com/evcorehq/ocpp16/chargepoint"
	domain "github.com/evcorehq/ocpp16/events"
	"github.com/evcorehq/ocppapi/events"
	pb "github.com/evcorehq/ocppapi/ocpp16/events"
)

// progressEvent returns the proto form of an event of package chargepoint
// that reports a diagnostics or log upload, a firmware update or a security
// event, or nil for any other event.
func progressEvent(event domain.Event) *events.Event {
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

func diagnosticsStatus(
	event chargepoint.DiagnosticsStatusReported,
) *events.Event {
	return wrap(
		event.Identity,
		&pb.Event{Body: &pb.Event_DiagnosticsStatusNotification{
			DiagnosticsStatusNotification: &pb.DiagnosticsStatusNotification{
				Status: pbconv.ProtoValue[pb.DiagnosticsStatus](
					event.Request.Status(), diagnosticsStatuses(),
				),
			},
		}},
	)
}

func firmwareStatus(event chargepoint.FirmwareStatusReported) *events.Event {
	return wrap(
		event.Identity,
		&pb.Event{Body: &pb.Event_FirmwareStatusNotification{
			FirmwareStatusNotification: &pb.FirmwareStatusNotification{
				Status: pbconv.ProtoValue[pb.FirmwareStatus](
					event.Request.Status(), firmwareStatuses(),
				),
			},
		}},
	)
}

func logStatus(event chargepoint.LogStatusReported) *events.Event {
	return wrap(
		event.Identity,
		&pb.Event{Body: &pb.Event_LogStatusNotification{
			LogStatusNotification: &pb.LogStatusNotification{
				Status: pbconv.ProtoValue[pb.UploadLogStatusEnumType](
					event.Request.Status(), uploadLogStatuses(),
				),
				RequestId: pbconv.OptionalInt32(event.Request.RequestId()),
			},
		}},
	)
}

func securityEvent(event chargepoint.SecurityEventReported) *events.Event {
	return wrap(
		event.Identity,
		&pb.Event{Body: &pb.Event_SecurityEventNotification{
			SecurityEventNotification: &pb.SecurityEventNotification{
				Type:      event.Request.Type(),
				Timestamp: pbconv.Timestamp(event.Request.Timestamp()),
				TechInfo:  event.Request.TechInfo(),
			},
		}},
	)
}

func signedFirmwareStatus(
	event chargepoint.SignedFirmwareStatusReported,
) *events.Event {
	return wrap(
		event.Identity,
		&pb.Event{Body: &pb.Event_SignedFirmwareStatusNotification{
			SignedFirmwareStatusNotification: &pb.
				SignedFirmwareStatusNotification{
				Status: pbconv.ProtoValue[pb.FirmwareStatusEnumType](
					event.Request.Status(), signedFirmwareStatuses(),
				),
				RequestId: pbconv.OptionalInt32(event.Request.RequestId()),
			},
		}},
	)
}
