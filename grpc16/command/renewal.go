package command

import (
	"context"

	"github.com/evcorehq/ocpp/grpc16/internal/pbconv"
	"github.com/evcorehq/ocpp16messages/certificatesigned"
	"github.com/evcorehq/ocpp16messages/extendedtriggermessage"
	pb "github.com/evcorehq/ocppapi/ocpp16/command"
)

// CertificateSigned sends CertificateSigned.req (OCPP 1.6 Security
// Whitepaper, use cases A02 and A03): the certificate that a Certificate
// Authority signed for the Charge Point. The server does not check the
// certificate: the Charge Point does (A02.FR.06).
func (s *Server) CertificateSigned(
	ctx context.Context,
	req *pb.CertificateSignedRequest,
) (*pb.CertificateSignedResponse, error) {
	request, err := certificatesigned.NewReq(certificatesigned.ReqFields{
		CertificateChain: req.GetCertificateChain(),
	})
	if err != nil {
		return nil, invalidArgument(err)
	}

	conf, err := send[certificatesigned.Req, certificatesigned.Conf](
		ctx, s.caller, req.GetStationId(), request,
	)
	if err != nil {
		return nil, err
	}

	return &pb.CertificateSignedResponse{
		Status: pbconv.ProtoValue[pb.CertificateSignedStatusEnumType](
			conf.Status(), certificateSignedStatuses(),
		),
	}, nil
}

// ExtendedTriggerMessage sends ExtendedTriggerMessage.req (OCPP 1.6 Security
// Whitepaper, section 5.5).
func (s *Server) ExtendedTriggerMessage(
	ctx context.Context,
	req *pb.ExtendedTriggerMessageRequest,
) (*pb.ExtendedTriggerMessageResponse, error) {
	request, err := extendedTriggerMessageRequest(req)
	if err != nil {
		return nil, invalidArgument(err)
	}

	conf, err := send[
		extendedtriggermessage.Req, extendedtriggermessage.Conf,
	](ctx, s.caller, req.GetStationId(), request)
	if err != nil {
		return nil, err
	}

	return &pb.ExtendedTriggerMessageResponse{
		Status: pbconv.ProtoValue[pb.TriggerMessageStatusEnumType](
			conf.Status(), extendedTriggerStatuses(),
		),
	}, nil
}

// extendedTriggerMessageRequest builds ExtendedTriggerMessage.req (OCPP 1.6
// Security Whitepaper, section 5.5) from its proto request.
func extendedTriggerMessageRequest(
	req *pb.ExtendedTriggerMessageRequest,
) (extendedtriggermessage.Req, error) {
	message, err := pbconv.SpecValue(
		requestedMessageField, req.GetRequestedMessage(),
		extendedMessageTriggers(),
	)
	if err != nil {
		return extendedtriggermessage.Req{}, err
	}

	connector, err := pbconv.OptionalInteger(connectorIDField, req.ConnectorId)
	if err != nil {
		return extendedtriggermessage.Req{}, err
	}

	return extendedtriggermessage.NewReq(extendedtriggermessage.ReqFields{
		RequestedMessage: message,
		ConnectorId:      connector,
	})
}
