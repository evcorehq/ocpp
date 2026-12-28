package decider

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/evcorehq/ocpp/grpc16/internal/pbconv"
	"github.com/evcorehq/ocpp16/chargepoint"
	port "github.com/evcorehq/ocpp16/decider"
	"github.com/evcorehq/ocpp16messages/authorize"
	"github.com/evcorehq/ocpp16messages/bootnotification"
	"github.com/evcorehq/ocpp16messages/datatransfer"
	"github.com/evcorehq/ocpp16messages/signcertificate"
	"github.com/evcorehq/ocpp16messages/starttransaction"
	"github.com/evcorehq/ocpp16messages/stoptransaction"
	types "github.com/evcorehq/ocpp16types"
	pb "github.com/evcorehq/ocppapi/ocpp16/decider"
	"google.golang.org/grpc"
)

// idTagInfoField is the name of the idTagInfo field in errors.
const idTagInfoField = "idTagInfo"

// statusField is the name of the status field in errors.
const statusField = "status"

// ErrInvalidAnswer is returned when the CSMS answers, but the answer breaks
// a rule of the spec, for example a RegistrationStatus that is not a spec
// value. The engine treats it as no answer and sends the fallback.
var ErrInvalidAnswer = errors.New("decider: answer breaks the spec")

// ErrNoIdTag is returned by [Client.StopTransaction] when the
// StopTransaction.req has no idTag: then there is nothing to decide, and the
// engine sends StopTransaction.conf without idTagInfo (OCPP 1.6, section
// 6.50).
var ErrNoIdTag = errors.New("decider: StopTransaction.req has no idTag")

// Client implements the Decider port.
var _ port.Decider = (*Client)(nil)

// Client calls the DeciderService of a CSMS. It implements the Decider port
// of package [github.com/evcorehq/ocpp16/decider].
//
// A Client is safe for concurrent use.
type Client struct {
	service pb.DeciderServiceClient
	clock   func() time.Time
}

// NewClient returns a Client that calls the DeciderService over conn, for
// example a [grpc.ClientConn]. clock gives currentTime of
// BootNotification.conf (OCPP 1.6, section 6.4); pass [time.Now] outside
// tests.
func NewClient(conn grpc.ClientConnInterface, clock func() time.Time) *Client {
	return &Client{service: pb.NewDeciderServiceClient(conn), clock: clock}
}

// BootNotification asks the CSMS whether it accepts the Charge Point (OCPP
// 1.6, section 4.2). The Conf carries the CSMS's status and interval, and
// currentTime from the clock.
func (c *Client) BootNotification(
	ctx context.Context,
	chargePoint chargepoint.Identity,
	request bootnotification.Req,
) (bootnotification.Conf, error) {
	const operation = "BootNotification"

	proto := &pb.BootNotificationRequest{
		StationId: string(chargePoint),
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
	}

	answer, err := c.service.BootNotification(ctx, proto)
	if err != nil {
		return bootnotification.Conf{}, failed(operation, err)
	}

	conf, err := bootNotificationConf(answer, c.clock())
	if err != nil {
		return bootnotification.Conf{}, invalid(operation, err)
	}

	return conf, nil
}

// Authorize asks the CSMS whether an idTag may charge (OCPP 1.6, section
// 4.1).
func (c *Client) Authorize(
	ctx context.Context,
	chargePoint chargepoint.Identity,
	request authorize.Req,
) (authorize.Conf, error) {
	const operation = "Authorize"

	answer, err := c.service.Authorize(ctx, &pb.AuthorizeRequest{
		StationId: string(chargePoint),
		IdTag:     pbconv.IdTag(request.IdTag()),
	})
	if err != nil {
		return authorize.Conf{}, failed(operation, err)
	}

	info, err := pbconv.IdTagInfo(idTagInfoField, answer.GetIdTagInfo())
	if err != nil {
		return authorize.Conf{}, invalid(operation, err)
	}

	conf, err := authorize.NewConf(authorize.ConfFields{IdTagInfo: info})
	if err != nil {
		return authorize.Conf{}, invalid(operation, err)
	}

	return conf, nil
}

// StartTransaction asks the CSMS for the idTagInfo of the idTag that started
// a transaction (OCPP 1.6, section 4.8). The engine issues the
// transactionId.
func (c *Client) StartTransaction(
	ctx context.Context,
	chargePoint chargepoint.Identity,
	request starttransaction.Req,
) (types.IdTagInfo, error) {
	const operation = "StartTransaction"

	reservation := request.ReservationId()

	var reservationID *int32

	if reservation != nil {
		id := reservation.Value()
		reservationID = &id
	}

	answer, err := c.service.StartTransaction(ctx, &pb.StartTransactionRequest{
		StationId:     string(chargePoint),
		ConnectorId:   request.ConnectorId().Value(),
		IdTag:         pbconv.IdTag(request.IdTag()),
		MeterStart:    request.MeterStart().Value(),
		ReservationId: reservationID,
		Timestamp:     pbconv.Timestamp(request.Timestamp()),
	})
	if err != nil {
		return types.IdTagInfo{}, failed(operation, err)
	}

	info, err := pbconv.IdTagInfo(idTagInfoField, answer.GetIdTagInfo())
	if err != nil {
		return types.IdTagInfo{}, invalid(operation, err)
	}

	return info, nil
}

// StopTransaction asks the CSMS for the idTagInfo of the idTag that stopped
// a transaction (OCPP 1.6, section 4.10). It returns [ErrNoIdTag] without a
// call when the request has no idTag.
func (c *Client) StopTransaction(
	ctx context.Context,
	chargePoint chargepoint.Identity,
	request stoptransaction.Req,
) (types.IdTagInfo, error) {
	const operation = "StopTransaction"

	tag := request.IdTag()
	if tag == nil {
		return types.IdTagInfo{}, ErrNoIdTag
	}

	answer, err := c.service.StopTransaction(ctx, &pb.StopTransactionRequest{
		StationId:       string(chargePoint),
		IdTag:           pbconv.IdTag(*tag),
		MeterStop:       request.MeterStop().Value(),
		Timestamp:       pbconv.Timestamp(request.Timestamp()),
		TransactionId:   request.TransactionId().Value(),
		Reason:          pbconv.Reason(request.Reason()),
		TransactionData: pbconv.MeterValues(request.TransactionData()),
	})
	if err != nil {
		return types.IdTagInfo{}, failed(operation, err)
	}

	info, err := pbconv.IdTagInfo(idTagInfoField, answer.GetIdTagInfo())
	if err != nil {
		return types.IdTagInfo{}, invalid(operation, err)
	}

	return info, nil
}

// DataTransfer asks the CSMS to answer vendor-specific data from the Charge
// Point (OCPP 1.6, section 4.3). vendorId, messageId and data pass through
// untouched.
func (c *Client) DataTransfer(
	ctx context.Context,
	chargePoint chargepoint.Identity,
	request datatransfer.Req,
) (datatransfer.Conf, error) {
	const operation = "DataTransfer"

	answer, err := c.service.DataTransfer(ctx, &pb.DataTransferRequest{
		StationId: string(chargePoint),
		VendorId:  request.VendorId().Value(),
		MessageId: pbconv.OptionalText(request.MessageId()),
		Data:      request.Data(),
	})
	if err != nil {
		return datatransfer.Conf{}, failed(operation, err)
	}

	status, err := pbconv.DataTransferStatus(statusField, answer.GetStatus())
	if err != nil {
		return datatransfer.Conf{}, invalid(operation, err)
	}

	conf, err := datatransfer.NewConf(datatransfer.ConfFields{
		Status: status,
		Data:   answer.Data,
	})
	if err != nil {
		return datatransfer.Conf{}, invalid(operation, err)
	}

	return conf, nil
}

// SignCertificate asks the CSMS whether it can get the Certificate Signing
// Request of the Charge Point signed (OCPP 1.6 Security Whitepaper, use
// cases A02 and A03). The csr passes through untouched.
func (c *Client) SignCertificate(
	ctx context.Context,
	chargePoint chargepoint.Identity,
	request signcertificate.Req,
) (signcertificate.Conf, error) {
	const operation = "SignCertificate"

	answer, err := c.service.SignCertificate(ctx, &pb.SignCertificateRequest{
		StationId: string(chargePoint),
		Csr:       request.Csr(),
	})
	if err != nil {
		return signcertificate.Conf{}, failed(operation, err)
	}

	status, err := pbconv.SpecValue(
		statusField, answer.GetStatus(), genericStatuses(),
	)
	if err != nil {
		return signcertificate.Conf{}, invalid(operation, err)
	}

	conf, err := signcertificate.NewConf(
		signcertificate.ConfFields{Status: status},
	)
	if err != nil {
		return signcertificate.Conf{}, invalid(operation, err)
	}

	return conf, nil
}

// genericStatuses lists GenericStatusEnumType (OCPP 1.6 Security Whitepaper,
// section 6.10), in the spec's order: the order of the ocppapi enum.
func genericStatuses() []types.GenericStatusEnumType {
	return []types.GenericStatusEnumType{
		types.GenericStatusEnumTypeAccepted,
		types.GenericStatusEnumTypeRejected,
	}
}

// bootNotificationConf builds BootNotification.conf from the CSMS's answer
// and the engine's clock.
func bootNotificationConf(
	answer *pb.BootNotificationResponse,
	now time.Time,
) (bootnotification.Conf, error) {
	status, err := pbconv.RegistrationStatus(statusField, answer.GetStatus())
	if err != nil {
		return bootnotification.Conf{}, fmt.Errorf("answer: %w", err)
	}

	interval, err := pbconv.Integer("interval", answer.GetInterval())
	if err != nil {
		return bootnotification.Conf{}, fmt.Errorf("answer: %w", err)
	}

	currentTime, err := types.NewDateTime(now.UTC().Format(time.RFC3339))
	if err != nil {
		return bootnotification.Conf{}, fmt.Errorf("currentTime: %w", err)
	}

	return bootnotification.NewConf(bootnotification.ConfFields{
		CurrentTime: currentTime,
		Interval:    interval,
		Status:      status,
	})
}

// failed wraps the error of a call that gave no answer.
func failed(operation string, err error) error {
	return fmt.Errorf("decider: %s: %w", operation, err)
}

// invalid wraps the reason an answer breaks the spec in [ErrInvalidAnswer].
func invalid(operation string, err error) error {
	return fmt.Errorf("%w: %s: %w", ErrInvalidAnswer, operation, err)
}
