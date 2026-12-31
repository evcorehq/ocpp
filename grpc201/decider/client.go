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
	asked, err := pbconv.FromRequest(request, new(messages.AuthorizeRequest))
	if err != nil {
		return authorize.Response{}, err
	}

	answer, err := c.service.Authorize(ctx, &pb.AuthorizeRequest{
		StationId: station.Value(), Request: asked,
	})
	if err != nil {
		return authorize.Response{}, fmt.Errorf(wrapCall, request, err)
	}

	return fromMessage[authorize.Response](answer.GetResponse())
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
	asked, err := pbconv.FromRequest(request, new(messages.DataTransferRequest))
	if err != nil {
		return datatransfer.Response{}, err
	}

	answer, err := c.service.DataTransfer(ctx, &pb.DataTransferRequest{
		StationId: station.Value(), Request: asked,
	})
	if err != nil {
		return datatransfer.Response{}, fmt.Errorf(wrapCall, request, err)
	}

	return fromMessage[datatransfer.Response](answer.GetResponse())
}

// Get15118EVCertificate implements the Decider port.
func (c *Client) Get15118EVCertificate(
	ctx context.Context,
	station ocpp201j.ChargingStationIdentity,
	request get15118evcertificate.Request,
) (get15118evcertificate.Response, error) {
	asked, err := pbconv.FromRequest(
		request,
		new(messages.Get15118EVCertificateRequest),
	)
	if err != nil {
		return get15118evcertificate.Response{}, err
	}

	answer, err := c.service.Get15118EVCertificate(
		ctx,
		&pb.Get15118EVCertificateRequest{
			StationId: station.Value(), Request: asked,
		},
	)
	if err != nil {
		return get15118evcertificate.Response{}, fmt.Errorf(
			wrapCall, request, err,
		)
	}

	return fromMessage[get15118evcertificate.Response](answer.GetResponse())
}

// GetCertificateStatus implements the Decider port.
func (c *Client) GetCertificateStatus(
	ctx context.Context,
	station ocpp201j.ChargingStationIdentity,
	request getcertificatestatus.Request,
) (getcertificatestatus.Response, error) {
	asked, err := pbconv.FromRequest(
		request,
		new(messages.GetCertificateStatusRequest),
	)
	if err != nil {
		return getcertificatestatus.Response{}, err
	}

	answer, err := c.service.GetCertificateStatus(
		ctx,
		&pb.GetCertificateStatusRequest{
			StationId: station.Value(), Request: asked,
		},
	)
	if err != nil {
		return getcertificatestatus.Response{}, fmt.Errorf(
			wrapCall, request, err,
		)
	}

	return fromMessage[getcertificatestatus.Response](answer.GetResponse())
}

// NotifyEVChargingNeeds implements the Decider port.
func (c *Client) NotifyEVChargingNeeds(
	ctx context.Context,
	station ocpp201j.ChargingStationIdentity,
	request notifyevchargingneeds.Request,
) (notifyevchargingneeds.Response, error) {
	asked, err := pbconv.FromRequest(
		request,
		new(messages.NotifyEVChargingNeedsRequest),
	)
	if err != nil {
		return notifyevchargingneeds.Response{}, err
	}

	answer, err := c.service.NotifyEVChargingNeeds(
		ctx,
		&pb.NotifyEVChargingNeedsRequest{
			StationId: station.Value(), Request: asked,
		},
	)
	if err != nil {
		return notifyevchargingneeds.Response{}, fmt.Errorf(
			wrapCall, request, err,
		)
	}

	return fromMessage[notifyevchargingneeds.Response](answer.GetResponse())
}

// NotifyEVChargingSchedule implements the Decider port.
func (c *Client) NotifyEVChargingSchedule(
	ctx context.Context,
	station ocpp201j.ChargingStationIdentity,
	request notifyevchargingschedule.Request,
) (notifyevchargingschedule.Response, error) {
	asked, err := pbconv.FromRequest(
		request,
		new(messages.NotifyEVChargingScheduleRequest),
	)
	if err != nil {
		return notifyevchargingschedule.Response{}, err
	}

	answer, err := c.service.NotifyEVChargingSchedule(
		ctx,
		&pb.NotifyEVChargingScheduleRequest{
			StationId: station.Value(), Request: asked,
		},
	)
	if err != nil {
		return notifyevchargingschedule.Response{}, fmt.Errorf(
			wrapCall, request, err,
		)
	}

	return fromMessage[notifyevchargingschedule.Response](answer.GetResponse())
}

// SignCertificate implements the Decider port.
func (c *Client) SignCertificate(
	ctx context.Context,
	station ocpp201j.ChargingStationIdentity,
	request signcertificate.Request,
) (signcertificate.Response, error) {
	asked, err := pbconv.FromRequest(
		request,
		new(messages.SignCertificateRequest),
	)
	if err != nil {
		return signcertificate.Response{}, err
	}

	answer, err := c.service.SignCertificate(ctx, &pb.SignCertificateRequest{
		StationId: station.Value(), Request: asked,
	})
	if err != nil {
		return signcertificate.Response{}, fmt.Errorf(wrapCall, request, err)
	}

	return fromMessage[signcertificate.Response](answer.GetResponse())
}

// TransactionEvent implements the Decider port.
func (c *Client) TransactionEvent(
	ctx context.Context,
	station ocpp201j.ChargingStationIdentity,
	request transactionevent.Request,
) (transactionevent.Response, error) {
	asked, err := pbconv.FromRequest(
		request,
		new(messages.TransactionEventRequest),
	)
	if err != nil {
		return transactionevent.Response{}, err
	}

	answer, err := c.service.TransactionEvent(ctx, &pb.TransactionEventRequest{
		StationId: station.Value(), Request: asked,
	})
	if err != nil {
		return transactionevent.Response{}, fmt.Errorf(wrapCall, request, err)
	}

	return fromMessage[transactionevent.Response](answer.GetResponse())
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
