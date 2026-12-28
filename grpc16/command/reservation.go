package command

import (
	"context"

	"github.com/evcorehq/ocpp/grpc16/internal/pbconv"
	"github.com/evcorehq/ocpp16messages/cancelreservation"
	"github.com/evcorehq/ocpp16messages/reservenow"
	pb "github.com/evcorehq/ocppapi/ocpp16/command"
)

// CancelReservation sends CancelReservation.req (OCPP 1.6, section 5.1).
func (s *Server) CancelReservation(
	ctx context.Context,
	req *pb.CancelReservationRequest,
) (*pb.CancelReservationResponse, error) {
	reservation, err := pbconv.Integer(
		reservationIDField, req.GetReservationId(),
	)
	if err != nil {
		return nil, invalidArgument(err)
	}

	request := cancelreservation.NewReq(cancelreservation.ReqFields{
		ReservationId: reservation,
	})

	conf, err := send[cancelreservation.Req, cancelreservation.Conf](
		ctx, s.caller, req.GetStationId(), request,
	)
	if err != nil {
		return nil, err
	}

	return &pb.CancelReservationResponse{
		Status: pbconv.ProtoValue[pb.CancelReservationStatus](
			conf.Status(), cancelReservationStatuses(),
		),
	}, nil
}

// ReserveNow sends ReserveNow.req (OCPP 1.6, section 5.13).
func (s *Server) ReserveNow(
	ctx context.Context,
	req *pb.ReserveNowRequest,
) (*pb.ReserveNowResponse, error) {
	request, err := reserveNowRequest(req)
	if err != nil {
		return nil, invalidArgument(err)
	}

	conf, err := send[reservenow.Req, reservenow.Conf](
		ctx, s.caller, req.GetStationId(), request,
	)
	if err != nil {
		return nil, err
	}

	return &pb.ReserveNowResponse{
		Status: pbconv.ProtoValue[pb.ReservationStatus](
			conf.Status(), reservationStatuses(),
		),
	}, nil
}

// reserveNowRequest builds ReserveNow.req (OCPP 1.6, section 6.37) from its
// proto request.
func reserveNowRequest(req *pb.ReserveNowRequest) (reservenow.Req, error) {
	connector, err := pbconv.Integer(connectorIDField, req.GetConnectorId())
	if err != nil {
		return reservenow.Req{}, err
	}

	expiry, err := pbconv.DateTime("expiryDate", req.GetExpiryDate())
	if err != nil {
		return reservenow.Req{}, err
	}

	tag, err := pbconv.IdToken(idTagField, req.GetIdTag())
	if err != nil {
		return reservenow.Req{}, err
	}

	parent, err := pbconv.OptionalIdToken("parentIdTag", req.ParentIdTag)
	if err != nil {
		return reservenow.Req{}, err
	}

	reservation, err := pbconv.Integer(
		reservationIDField, req.GetReservationId(),
	)
	if err != nil {
		return reservenow.Req{}, err
	}

	return reservenow.NewReq(reservenow.ReqFields{
		ConnectorId:   connector,
		ExpiryDate:    expiry,
		IdTag:         tag,
		ParentIdTag:   parent,
		ReservationId: reservation,
	})
}
