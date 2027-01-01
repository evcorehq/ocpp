//go:build !unit && !integration

package decider_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/evcorehq/ocpp/grpc21/decider"
	"github.com/evcorehq/ocpp/grpc21/internal/testutil"
	"github.com/evcorehq/ocpp/internal/pbjson"
	"github.com/evcorehq/ocpp21j"
	"github.com/evcorehq/ocpp21messages/authorize"
	"github.com/evcorehq/ocpp21messages/bootnotification"
	"github.com/evcorehq/ocpp21messages/datatransfer"
	"github.com/evcorehq/ocpp21messages/get15118evcertificate"
	"github.com/evcorehq/ocpp21messages/getcertificatechainstatus"
	"github.com/evcorehq/ocpp21messages/getcertificatestatus"
	"github.com/evcorehq/ocpp21messages/notifyevchargingneeds"
	"github.com/evcorehq/ocpp21messages/notifyevchargingschedule"
	"github.com/evcorehq/ocpp21messages/notifysettlement"
	"github.com/evcorehq/ocpp21messages/openperiodiceventstream"
	"github.com/evcorehq/ocpp21messages/pulldynamicscheduleupdate"
	"github.com/evcorehq/ocpp21messages/signcertificate"
	"github.com/evcorehq/ocpp21messages/transactionevent"
	"github.com/evcorehq/ocpp21messages/vatnumbervalidation"
	pb "github.com/evcorehq/ocppapi/ocpp21/decider"
	"github.com/evcorehq/ocppapi/ocpp21/messages"
	"github.com/evcorehq/ocppapi/ocpp21/types"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
)

const (
	root      = ".."
	stationId = "CS001"
	ofRequest = "Request"

	actionAuthorize                 = "Authorize"
	actionBoot                      = "BootNotification"
	actionDataTransfer              = "DataTransfer"
	actionSignCertificate           = "SignCertificate"
	actionTransactionEvent          = "TransactionEvent"
	actionGet15118EVCertificate     = "Get15118EVCertificate"
	actionGetCertificateChainStatus = "GetCertificateChainStatus"
	actionGetCertificateStatus      = "GetCertificateStatus"
	actionNotifyEVChargingNeeds     = "NotifyEVChargingNeeds"
	actionNotifyEVChargingSchedule  = "NotifyEVChargingSchedule"
	actionNotifySettlement          = "NotifySettlement"
	actionOpenPeriodicEventStream   = "OpenPeriodicEventStream"
	actionPullDynamicScheduleUpdate = "PullDynamicScheduleUpdate"
	actionVatNumberValidation       = "VatNumberValidation"
)

var errDown = errors.New("the CSMS is down")

// csms is a DeciderService that answers with the sample responses.
type csms struct {
	t *testing.T
	// err is the error of every call, if any.
	err error
	// silent leaves the response out of the answer.
	silent bool
}

// asked is a request of the DeciderService.
type asked[Q proto.Message] interface {
	GetStationId() string
	GetRequest() Q
}

// check fails the test unless the CSMS got the station and every field.
func check[Q proto.Message](service csms, action string, got asked[Q]) {
	service.t.Helper()

	if got.GetStationId() != stationId {
		service.t.Errorf("%s: station %q", action, got.GetStationId())
	}

	text, err := pbjson.ToJSON(got.GetRequest())
	if err != nil {
		service.t.Error(err)

		return
	}

	want := testutil.Payload(service.t, root, action+ofRequest)
	testutil.CheckJSON(service.t, text, want.Full)
}

// response sets message to the sample response of the Action.
//
//nolint:ireturn // R is a type parameter, not an interface.
func response[R proto.Message](
	service csms,
	action string,
	message R,
) (R, error) {
	service.t.Helper()

	var none R

	if service.err != nil || service.silent {
		return none, service.err
	}

	sample := testutil.Payload(service.t, root, action+"Response")

	return message, pbjson.FromJSON(sample.Full, message)
}

func (c csms) Authorize(
	_ context.Context, request *pb.AuthorizeRequest, _ ...grpc.CallOption,
) (*pb.AuthorizeResponse, error) {
	check(c, actionAuthorize, request)

	answer, err := response(c, actionAuthorize, new(messages.AuthorizeResponse))

	return &pb.AuthorizeResponse{Response: answer}, err
}

func (c csms) BootNotification(
	_ context.Context, request *pb.BootNotificationRequest,
	_ ...grpc.CallOption,
) (*pb.BootNotificationResponse, error) {
	check(c, actionBoot, request)

	answer, err := response(
		c, actionBoot, new(messages.BootNotificationResponse),
	)

	return &pb.BootNotificationResponse{
		Status:     answer.GetStatus(),
		Interval:   answer.GetInterval(),
		StatusInfo: answer.GetStatusInfo(),
	}, err
}

func (c csms) DataTransfer(
	_ context.Context, request *pb.DataTransferRequest, _ ...grpc.CallOption,
) (*pb.DataTransferResponse, error) {
	check(c, actionDataTransfer, request)

	answer, err := response(
		c, actionDataTransfer, new(messages.DataTransferResponse),
	)

	return &pb.DataTransferResponse{Response: answer}, err
}

func (c csms) SignCertificate(
	_ context.Context, request *pb.SignCertificateRequest,
	_ ...grpc.CallOption,
) (*pb.SignCertificateResponse, error) {
	check(c, actionSignCertificate, request)

	answer, err := response(
		c, actionSignCertificate, new(messages.SignCertificateResponse),
	)

	return &pb.SignCertificateResponse{Response: answer}, err
}

func (c csms) TransactionEvent(
	_ context.Context, request *pb.TransactionEventRequest,
	_ ...grpc.CallOption,
) (*pb.TransactionEventResponse, error) {
	check(c, actionTransactionEvent, request)

	answer, err := response(
		c, actionTransactionEvent, new(messages.TransactionEventResponse),
	)

	return &pb.TransactionEventResponse{Response: answer}, err
}

func (c csms) Get15118EVCertificate(
	_ context.Context, request *pb.Get15118EVCertificateRequest,
	_ ...grpc.CallOption,
) (*pb.Get15118EVCertificateResponse, error) {
	check(c, actionGet15118EVCertificate, request)

	answer, err := response(
		c, actionGet15118EVCertificate,
		new(messages.Get15118EVCertificateResponse),
	)

	return &pb.Get15118EVCertificateResponse{Response: answer}, err
}

func (c csms) GetCertificateChainStatus(
	_ context.Context, request *pb.GetCertificateChainStatusRequest,
	_ ...grpc.CallOption,
) (*pb.GetCertificateChainStatusResponse, error) {
	check(c, actionGetCertificateChainStatus, request)

	answer, err := response(
		c, actionGetCertificateChainStatus,
		new(messages.GetCertificateChainStatusResponse),
	)

	return &pb.GetCertificateChainStatusResponse{Response: answer}, err
}

func (c csms) GetCertificateStatus(
	_ context.Context, request *pb.GetCertificateStatusRequest,
	_ ...grpc.CallOption,
) (*pb.GetCertificateStatusResponse, error) {
	check(c, actionGetCertificateStatus, request)

	answer, err := response(
		c, actionGetCertificateStatus,
		new(messages.GetCertificateStatusResponse),
	)

	return &pb.GetCertificateStatusResponse{Response: answer}, err
}

func (c csms) NotifyEVChargingNeeds(
	_ context.Context, request *pb.NotifyEVChargingNeedsRequest,
	_ ...grpc.CallOption,
) (*pb.NotifyEVChargingNeedsResponse, error) {
	check(c, actionNotifyEVChargingNeeds, request)

	answer, err := response(
		c, actionNotifyEVChargingNeeds,
		new(messages.NotifyEVChargingNeedsResponse),
	)

	return &pb.NotifyEVChargingNeedsResponse{Response: answer}, err
}

func (c csms) NotifyEVChargingSchedule(
	_ context.Context, request *pb.NotifyEVChargingScheduleRequest,
	_ ...grpc.CallOption,
) (*pb.NotifyEVChargingScheduleResponse, error) {
	check(c, actionNotifyEVChargingSchedule, request)

	answer, err := response(
		c, actionNotifyEVChargingSchedule,
		new(messages.NotifyEVChargingScheduleResponse),
	)

	return &pb.NotifyEVChargingScheduleResponse{Response: answer}, err
}

func (c csms) NotifySettlement(
	_ context.Context, request *pb.NotifySettlementRequest,
	_ ...grpc.CallOption,
) (*pb.NotifySettlementResponse, error) {
	check(c, actionNotifySettlement, request)

	answer, err := response(
		c, actionNotifySettlement,
		new(messages.NotifySettlementResponse),
	)

	return &pb.NotifySettlementResponse{Response: answer}, err
}

func (c csms) OpenPeriodicEventStream(
	_ context.Context, request *pb.OpenPeriodicEventStreamRequest,
	_ ...grpc.CallOption,
) (*pb.OpenPeriodicEventStreamResponse, error) {
	check(c, actionOpenPeriodicEventStream, request)

	answer, err := response(
		c, actionOpenPeriodicEventStream,
		new(messages.OpenPeriodicEventStreamResponse),
	)

	return &pb.OpenPeriodicEventStreamResponse{Response: answer}, err
}

func (c csms) PullDynamicScheduleUpdate(
	_ context.Context, request *pb.PullDynamicScheduleUpdateRequest,
	_ ...grpc.CallOption,
) (*pb.PullDynamicScheduleUpdateResponse, error) {
	check(c, actionPullDynamicScheduleUpdate, request)

	answer, err := response(
		c, actionPullDynamicScheduleUpdate,
		new(messages.PullDynamicScheduleUpdateResponse),
	)

	return &pb.PullDynamicScheduleUpdateResponse{Response: answer}, err
}

func (c csms) VatNumberValidation(
	_ context.Context, request *pb.VatNumberValidationRequest,
	_ ...grpc.CallOption,
) (*pb.VatNumberValidationResponse, error) {
	check(c, actionVatNumberValidation, request)

	answer, err := response(
		c, actionVatNumberValidation,
		new(messages.VatNumberValidationResponse),
	)

	return &pb.VatNumberValidationResponse{Response: answer}, err
}

// call is one method of the Client.
type call func(
	*testing.T, *decider.Client, json.RawMessage,
) (json.RawMessage, error)

// method returns the call of one method, with the payloads as JSON.
func method[Q ocpp21j.RequestPayload, R ocpp21j.ResponsePayload](
	ask func(
		*decider.Client, context.Context,
		ocpp21j.ChargingStationIdentity, Q,
	) (R, error),
) call {
	return func(
		t *testing.T, client *decider.Client, payload json.RawMessage,
	) (json.RawMessage, error) {
		t.Helper()

		answer, err := ask(client, t.Context(),
			testutil.Identity(t, stationId),
			testutil.Request[Q](t, string(payload)))
		if err != nil {
			return nil, err
		}

		return ocpp21j.EncodeResponse(answer)
	}
}

func calls() map[string]call {
	return map[string]call{
		actionAuthorize: method[
			authorize.Request, authorize.Response,
		]((*decider.Client).Authorize),
		actionBoot: method[
			bootnotification.Request, bootnotification.Response,
		]((*decider.Client).BootNotification),
		actionDataTransfer: method[
			datatransfer.Request, datatransfer.Response,
		]((*decider.Client).DataTransfer),
		actionSignCertificate: method[
			signcertificate.Request, signcertificate.Response,
		]((*decider.Client).SignCertificate),
		actionTransactionEvent: method[
			transactionevent.Request, transactionevent.Response,
		]((*decider.Client).TransactionEvent),
		actionGet15118EVCertificate: method[
			get15118evcertificate.Request, get15118evcertificate.Response,
		]((*decider.Client).Get15118EVCertificate),
		actionGetCertificateChainStatus: method[
			getcertificatechainstatus.Request,
			getcertificatechainstatus.Response,
		]((*decider.Client).GetCertificateChainStatus),
		actionGetCertificateStatus: method[
			getcertificatestatus.Request, getcertificatestatus.Response,
		]((*decider.Client).GetCertificateStatus),
		actionNotifyEVChargingNeeds: method[
			notifyevchargingneeds.Request, notifyevchargingneeds.Response,
		]((*decider.Client).NotifyEVChargingNeeds),
		actionNotifyEVChargingSchedule: method[
			notifyevchargingschedule.Request, notifyevchargingschedule.Response,
		]((*decider.Client).NotifyEVChargingSchedule),
		actionNotifySettlement: method[
			notifysettlement.Request, notifysettlement.Response,
		]((*decider.Client).NotifySettlement),
		actionOpenPeriodicEventStream: method[
			openperiodiceventstream.Request, openperiodiceventstream.Response,
		]((*decider.Client).OpenPeriodicEventStream),
		actionPullDynamicScheduleUpdate: method[
			pulldynamicscheduleupdate.Request,
			pulldynamicscheduleupdate.Response,
		]((*decider.Client).PullDynamicScheduleUpdate),
		actionVatNumberValidation: method[
			vatnumbervalidation.Request, vatnumbervalidation.Response,
		]((*decider.Client).VatNumberValidation),
	}
}

// without returns the JSON object without the fields.
func without(
	t *testing.T,
	text json.RawMessage,
	fields ...string,
) json.RawMessage {
	t.Helper()

	var object map[string]json.RawMessage

	err := json.Unmarshal(text, &object)
	testutil.NoError(t, err)

	for _, field := range fields {
		delete(object, field)
	}

	left, err := json.Marshal(object)
	testutil.NoError(t, err)

	return left
}

func TestClient(t *testing.T) {
	t.Parallel()

	for action, ask := range calls() {
		t.Run(action, func(t *testing.T) {
			t.Parallel()

			request := testutil.Payload(t, root, action+ofRequest).Full
			want := testutil.Payload(t, root, action+"Response").Full

			got, err := ask(t, decider.NewClient(
				csms{t: t, err: nil, silent: false},
			), request)
			testutil.NoError(t, err)

			// The engine sets the time of the boot, and the Decider API has
			// no customData for it.
			if action == actionBoot {
				got = without(t, got, "currentTime", "customData")
				want = without(t, want, "currentTime", "customData")
			}

			testutil.CheckJSON(t, got, want)
		})
	}
}

func TestClient_noAnswer(t *testing.T) {
	t.Parallel()

	for action, ask := range calls() {
		request := testutil.Payload(t, root, action+ofRequest).Full

		for want, service := range map[error]csms{
			errDown:                  {t: t, err: errDown, silent: false},
			decider.ErrInvalidAnswer: {t: t, err: nil, silent: true},
		} {
			_, err := ask(t, decider.NewClient(service), request)
			if !errors.Is(err, want) {
				t.Errorf("%s: got %v, want %v", action, err, want)
			}
		}
	}
}

// wrongCSMS answers Authorize with a response that breaks the spec.
type wrongCSMS struct {
	csms

	answer *messages.AuthorizeResponse
}

func (w wrongCSMS) Authorize(
	context.Context, *pb.AuthorizeRequest, ...grpc.CallOption,
) (*pb.AuthorizeResponse, error) {
	return &pb.AuthorizeResponse{Response: w.answer}, nil
}

// A response without a required field, or with an unknown value, is no answer.
func TestClient_invalidResponse(t *testing.T) {
	t.Parallel()

	const unknown = 99

	unknownStatus := new(messages.AuthorizeResponse)
	unknownStatus.IdTokenInfo = new(types.IdTokenInfoType)
	unknownStatus.IdTokenInfo.Status = unknown

	ask := calls()[actionAuthorize]
	request := testutil.Payload(t, root, actionAuthorize+ofRequest).Full

	for name, answer := range map[string]*messages.AuthorizeResponse{
		"no idTokenInfo": new(messages.AuthorizeResponse),
		"unknown status": unknownStatus,
	} {
		_, err := ask(t, decider.NewClient(wrongCSMS{
			csms: csms{t: t, err: nil, silent: false}, answer: answer,
		}), request)
		if !errors.Is(err, decider.ErrInvalidAnswer) {
			t.Errorf("%s: got %v, want ErrInvalidAnswer", name, err)
		}
	}
}
