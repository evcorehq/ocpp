package decider

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/evcorehq/ocpp/grpc201/internal/pbconv"
	"github.com/evcorehq/ocpp/internal/pbjson"
	port "github.com/evcorehq/ocpp201/decider"
	"github.com/evcorehq/ocpp201j"
	"github.com/evcorehq/ocpp201messages/authorize"
	"github.com/evcorehq/ocpp201messages/bootnotification"
	"github.com/evcorehq/ocpp201messages/datatransfer"
	"github.com/evcorehq/ocpp201messages/get15118evcertificate"
	"github.com/evcorehq/ocpp201messages/getcertificatestatus"
	"github.com/evcorehq/ocpp201messages/notifyevchargingneeds"
	"github.com/evcorehq/ocpp201messages/notifyevchargingschedule"
	"github.com/evcorehq/ocpp201messages/signcertificate"
	"github.com/evcorehq/ocpp201messages/transactionevent"
	pb "github.com/evcorehq/ocppapi/ocpp201/decider"
	"github.com/evcorehq/ocppapi/ocpp201/messages"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// ErrInvalidAnswer reports an answer of the CSMS that breaks a rule of the
// spec. It counts as no answer.
var ErrInvalidAnswer = errors.New("decider: invalid answer")

// wrapCall is the error format of a call that gave no answer.
const wrapCall = "decider: %T: %w"

// Client asks the DeciderService of the CSMS. It is safe for concurrent use.
type Client struct {
	service pb.DeciderServiceClient
}

var _ port.Decider = (*Client)(nil)

// NewClient returns a Client that calls service, for example
// pb.NewDeciderServiceClient(connection).
func NewClient(service pb.DeciderServiceClient) *Client {
	return &Client{service: service}
}

// Authorize implements the Decider port.
func (c *Client) Authorize(
	ctx context.Context,
	station ocpp201j.ChargingStationIdentity,
	request authorize.Request,
) (authorize.Response, error) {
	return ask[authorize.Response](
		ctx, request, new(messages.AuthorizeRequest), c.service.Authorize,
		func(asked *messages.AuthorizeRequest) *pb.AuthorizeRequest {
			return &pb.AuthorizeRequest{
				StationId: station.Value(), Request: asked,
			}
		},
	)
}

// BootNotification implements the Decider port. The currentTime of the
// response is the time of the call; the engine sets it from its own clock.
func (c *Client) BootNotification(
	ctx context.Context,
	station ocpp201j.ChargingStationIdentity,
	request bootnotification.Request,
) (bootnotification.Response, error) {
	asked, err := pbconv.FromRequest(
		request,
		new(messages.BootNotificationRequest),
	)
	if err != nil {
		return bootnotification.Response{}, err
	}

	answer, err := c.service.BootNotification(ctx, &pb.BootNotificationRequest{
		StationId: station.Value(), Request: asked,
	})
	if err != nil {
		return bootnotification.Response{}, fmt.Errorf(wrapCall, request, err)
	}

	return fromMessage[bootnotification.Response](
		&messages.BootNotificationResponse{
			CurrentTime: timestamppb.New(time.Now().Truncate(time.Second)),
			Interval:    answer.GetInterval(),
			Status:      answer.GetStatus(),
			StatusInfo:  answer.GetStatusInfo(),
			CustomData:  nil,
		},
	)
}

// DataTransfer implements the Decider port.
func (c *Client) DataTransfer(
	ctx context.Context,
	station ocpp201j.ChargingStationIdentity,
	request datatransfer.Request,
) (datatransfer.Response, error) {
	return ask[datatransfer.Response](
		ctx, request, new(messages.DataTransferRequest), c.service.DataTransfer,
		func(asked *messages.DataTransferRequest) *pb.DataTransferRequest {
			return &pb.DataTransferRequest{
				StationId: station.Value(), Request: asked,
			}
		},
	)
}

// Get15118EVCertificate implements the Decider port.
func (c *Client) Get15118EVCertificate(
	ctx context.Context,
	station ocpp201j.ChargingStationIdentity,
	request get15118evcertificate.Request,
) (get15118evcertificate.Response, error) {
	return ask[get15118evcertificate.Response](
		ctx,
		request,
		new(messages.Get15118EVCertificateRequest),
		c.service.Get15118EVCertificate,
		func(
			asked *messages.Get15118EVCertificateRequest,
		) *pb.Get15118EVCertificateRequest {
			return &pb.Get15118EVCertificateRequest{
				StationId: station.Value(), Request: asked,
			}
		},
	)
}

// GetCertificateStatus implements the Decider port.
func (c *Client) GetCertificateStatus(
	ctx context.Context,
	station ocpp201j.ChargingStationIdentity,
	request getcertificatestatus.Request,
) (getcertificatestatus.Response, error) {
	return ask[getcertificatestatus.Response](
		ctx,
		request,
		new(messages.GetCertificateStatusRequest),
		c.service.GetCertificateStatus,
		func(
			asked *messages.GetCertificateStatusRequest,
		) *pb.GetCertificateStatusRequest {
			return &pb.GetCertificateStatusRequest{
				StationId: station.Value(), Request: asked,
			}
		},
	)
}

// NotifyEVChargingNeeds implements the Decider port.
func (c *Client) NotifyEVChargingNeeds(
	ctx context.Context,
	station ocpp201j.ChargingStationIdentity,
	request notifyevchargingneeds.Request,
) (notifyevchargingneeds.Response, error) {
	return ask[notifyevchargingneeds.Response](
		ctx,
		request,
		new(messages.NotifyEVChargingNeedsRequest),
		c.service.NotifyEVChargingNeeds,
		func(
			asked *messages.NotifyEVChargingNeedsRequest,
		) *pb.NotifyEVChargingNeedsRequest {
			return &pb.NotifyEVChargingNeedsRequest{
				StationId: station.Value(), Request: asked,
			}
		},
	)
}

// NotifyEVChargingSchedule implements the Decider port.
func (c *Client) NotifyEVChargingSchedule(
	ctx context.Context,
	station ocpp201j.ChargingStationIdentity,
	request notifyevchargingschedule.Request,
) (notifyevchargingschedule.Response, error) {
	return ask[notifyevchargingschedule.Response](
		ctx,
		request,
		new(messages.NotifyEVChargingScheduleRequest),
		c.service.NotifyEVChargingSchedule,
		func(
			asked *messages.NotifyEVChargingScheduleRequest,
		) *pb.NotifyEVChargingScheduleRequest {
			return &pb.NotifyEVChargingScheduleRequest{
				StationId: station.Value(), Request: asked,
			}
		},
	)
}

// SignCertificate implements the Decider port.
func (c *Client) SignCertificate(
	ctx context.Context,
	station ocpp201j.ChargingStationIdentity,
	request signcertificate.Request,
) (signcertificate.Response, error) {
	return ask[signcertificate.Response](
		ctx,
		request,
		new(messages.SignCertificateRequest),
		c.service.SignCertificate,
		func(
			asked *messages.SignCertificateRequest,
		) *pb.SignCertificateRequest {
			return &pb.SignCertificateRequest{
				StationId: station.Value(), Request: asked,
			}
		},
	)
}

// TransactionEvent implements the Decider port.
func (c *Client) TransactionEvent(
	ctx context.Context,
	station ocpp201j.ChargingStationIdentity,
	request transactionevent.Request,
) (transactionevent.Response, error) {
	return ask[transactionevent.Response](
		ctx,
		request,
		new(messages.TransactionEventRequest),
		c.service.TransactionEvent,
		func(
			asked *messages.TransactionEventRequest,
		) *pb.TransactionEventRequest {
			return &pb.TransactionEventRequest{
				StationId: station.Value(), Request: asked,
			}
		},
	)
}

// ask sends request to the CSMS with call, and returns the response of the spec
// in its answer. asked gets the request in the form of the API, and wrap adds
// the station to it.
//
//nolint:ireturn // R is a type parameter, not an interface.
func ask[
	R ocpp201j.ResponsePayload,
	Q ocpp201j.RequestPayload,
	M, P proto.Message,
	W any,
	A interface{ GetResponse() P },
](
	ctx context.Context,
	request Q,
	asked M,
	call func(context.Context, W, ...grpc.CallOption) (A, error),
	wrap func(M) W,
) (R, error) {
	var none R

	asked, err := pbconv.FromRequest(request, asked)
	if err != nil {
		return none, err
	}

	answer, err := call(ctx, wrap(asked))
	if err != nil {
		return none, fmt.Errorf(wrapCall, request, err)
	}

	return fromMessage[R](answer.GetResponse())
}

// fromMessage returns the response of the spec in the answer of the CSMS, or
// an error that wraps [ErrInvalidAnswer].
//
//nolint:ireturn // R is a type parameter, not an interface.
func fromMessage[R ocpp201j.ResponsePayload](message proto.Message) (R, error) {
	response, err := decode[R](message)
	if err != nil {
		return response, fmt.Errorf("%w: %T: %w", ErrInvalidAnswer, response,
			err)
	}

	return response, nil
}

//nolint:ireturn // R is a type parameter, not an interface.
func decode[R ocpp201j.ResponsePayload](message proto.Message) (R, error) {
	var none R

	if !message.ProtoReflect().IsValid() {
		return none, errNoResponse
	}

	payload, err := pbjson.ToJSON(message)
	if err != nil {
		return none, err
	}

	return ocpp201j.DecodeResponse[R](payload)
}

// errNoResponse reports an answer without a response.
var errNoResponse = errors.New("no response")
