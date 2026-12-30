package pbconv

import (
	"github.com/evcorehq/ocpp16messages/starttransaction"
	"github.com/evcorehq/ocpp16messages/statusnotification"
	types "github.com/evcorehq/ocpp16types"
	"github.com/evcorehq/ocppapi/ocpp16/events"
	pb "github.com/evcorehq/ocppapi/ocpp16/types"
)

// StatusNotification returns the proto form of a StatusNotification.req
// (section 6.47).
func StatusNotification(
	request statusnotification.Req,
) *events.StatusNotification {
	return &events.StatusNotification{
		ConnectorId: request.ConnectorId().Value(),
		ErrorCode: ProtoValue[pb.ChargePointErrorCode](
			request.ErrorCode(),
		),
		Info:            OptionalText(request.Info()),
		Status:          ProtoValue[pb.ChargePointStatus](request.Status()),
		Timestamp:       OptionalTimestamp(request.Timestamp()),
		VendorId:        OptionalText(request.VendorId()),
		VendorErrorCode: OptionalText(request.VendorErrorCode()),
	}
}

// StartTransaction returns the proto form of a StartTransaction.req (section
// 6.45) with its answer (section 6.46).
func StartTransaction(
	request starttransaction.Req, response starttransaction.Conf,
) *events.StartTransaction {
	info := response.IdTagInfo()

	return &events.StartTransaction{
		ConnectorId:   request.ConnectorId().Value(),
		IdTag:         IdTag(request.IdTag()),
		MeterStart:    request.MeterStart().Value(),
		ReservationId: OptionalInt32(request.ReservationId()),
		Timestamp:     Timestamp(request.Timestamp()),
		TransactionId: response.TransactionId().Value(),
		IdTagInfo:     IdTagInfoProto(&info),
	}
}

// OptionalIdTag returns the text of an optional IdToken (section 7.28), or
// nil.
func OptionalIdTag(token *types.IdToken) *string {
	if token == nil {
		return nil
	}

	idTag := IdTag(*token)

	return &idTag
}
