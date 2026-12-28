package command

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"

	"github.com/evcorehq/ocpp/grpc16/internal/pbconv"
	"github.com/evcorehq/ocpp16/chargepoint"
	"github.com/evcorehq/ocpp16/outbound"
	"github.com/evcorehq/ocpp16j"
	"github.com/evcorehq/ocpp16messages/changeavailability"
	"github.com/evcorehq/ocpp16messages/changeconfiguration"
	"github.com/evcorehq/ocpp16messages/clearcache"
	"github.com/evcorehq/ocpp16messages/datatransfer"
	"github.com/evcorehq/ocpp16messages/getconfiguration"
	"github.com/evcorehq/ocpp16messages/remotestarttransaction"
	"github.com/evcorehq/ocpp16messages/remotestoptransaction"
	"github.com/evcorehq/ocpp16messages/reset"
	"github.com/evcorehq/ocpp16messages/unlockconnector"
	types "github.com/evcorehq/ocpp16types"
	pb "github.com/evcorehq/ocppapi/ocpp16/command"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// ErrNotConnected is the error a [Caller] returns when the Charge Point has
// no open connection. The server answers Unavailable at once: a command to
// an offline station fails, and nothing is kept for later.
var ErrNotConnected = errors.New("command: Charge Point not connected")

// ErrNoAnswer is the error a [Caller] returns when the Charge Point sent no
// answer within the session's own timeout (OCPP-J 1.6, section 4.1.1). The
// server answers DeadlineExceeded: the Charge Point may have run the
// command.
var ErrNoAnswer = errors.New("command: no answer from the Charge Point")

// ErrInvalidCall is the error a [Caller] returns when it refuses to send the
// Call, because a value in it breaks the spec. The server answers
// InvalidArgument.
var ErrInvalidCall = errors.New("command: invalid value in the Call")

// Caller sends a Call to a connected Charge Point and waits for its answer.
// The core implements it on the Charge Point's session: one CALL in flight
// at a time, and the session's own timeout (OCPP-J 1.6, section 4.1.1).
type Caller interface {
	// Call sends call to the Charge Point and returns its answer: an
	// ocpp16j.CallResult or an ocpp16j.CallError with the UniqueId of call.
	//
	// The error must be, or wrap, one of these:
	//   - ErrNotConnected: the Charge Point has no open connection, and
	//     nothing was sent.
	//   - ErrInvalidCall: a value in call breaks the spec, and nothing was
	//     sent.
	//   - ErrNoAnswer: the Charge Point sent no answer within the
	//     session's timeout.
	//   - ctx.Err(): ctx ended first.
	//
	// The server answers Internal to any other error.
	Call(
		ctx context.Context,
		chargePoint chargepoint.Identity,
		call ocpp16j.Call,
	) (ocpp16j.Message, error)
}

// unimplemented answers Unimplemented to an operation the Server does not
// have, such as one a newer ocppapi adds.
type unimplemented = pb.UnimplementedCommandServiceServer

// The names in errors of the fields that several requests have.
const (
	certificateTypeField  = "certificateType"
	connectorIDField      = "connectorId"
	idTagField            = "idTag"
	requestedMessageField = "requestedMessage"
	reservationIDField    = "reservationId"
	retriesField          = "retries"
	retryIntervalField    = "retryInterval"
)

// Server is the CommandService of OCPP 1.6.
//
// A Server is safe for concurrent use when its Caller is.
type Server struct {
	pb.UnimplementedCommandServiceServer

	caller Caller
}

// NewServer returns a Server that sends each command through caller.
// Register it with pb.RegisterCommandServiceServer.
func NewServer(caller Caller) *Server {
	return &Server{
		UnimplementedCommandServiceServer: unimplemented{},
		caller:                            caller,
	}
}

// ChangeAvailability sends ChangeAvailability.req (OCPP 1.6, section 5.2).
func (s *Server) ChangeAvailability(
	ctx context.Context,
	req *pb.ChangeAvailabilityRequest,
) (*pb.ChangeAvailabilityResponse, error) {
	connector, err := pbconv.Integer(connectorIDField, req.GetConnectorId())
	if err != nil {
		return nil, invalidArgument(err)
	}

	kind, err := pbconv.SpecValue("type", req.GetType(), availabilityTypes())
	if err != nil {
		return nil, invalidArgument(err)
	}

	request, err := changeavailability.NewReq(changeavailability.ReqFields{
		ConnectorId: connector,
		Type:        kind,
	})
	if err != nil {
		return nil, invalidArgument(err)
	}

	conf, err := send[changeavailability.Req, changeavailability.Conf](
		ctx, s.caller, req.GetStationId(), request,
	)
	if err != nil {
		return nil, err
	}

	return &pb.ChangeAvailabilityResponse{
		Status: pbconv.ProtoValue[pb.AvailabilityStatus](
			conf.Status(), availabilityStatuses(),
		),
	}, nil
}

// ChangeConfiguration sends ChangeConfiguration.req (OCPP 1.6, section
// 5.3).
func (s *Server) ChangeConfiguration(
	ctx context.Context,
	req *pb.ChangeConfigurationRequest,
) (*pb.ChangeConfigurationResponse, error) {
	key, err := types.NewCiString50Type(req.GetKey())
	if err != nil {
		return nil, invalidArgument(fmt.Errorf("key: %w", err))
	}

	value, err := types.NewCiString500Type(req.GetValue())
	if err != nil {
		return nil, invalidArgument(fmt.Errorf("value: %w", err))
	}

	request := changeconfiguration.NewReq(changeconfiguration.ReqFields{
		Key:   key,
		Value: value,
	})

	conf, err := send[changeconfiguration.Req, changeconfiguration.Conf](
		ctx, s.caller, req.GetStationId(), request,
	)
	if err != nil {
		return nil, err
	}

	return &pb.ChangeConfigurationResponse{
		Status: pbconv.ProtoValue[pb.ConfigurationStatus](
			conf.Status(), configurationStatuses(),
		),
	}, nil
}

// ClearCache sends ClearCache.req (OCPP 1.6, section 5.4).
func (s *Server) ClearCache(
	ctx context.Context,
	req *pb.ClearCacheRequest,
) (*pb.ClearCacheResponse, error) {
	conf, err := send[clearcache.Req, clearcache.Conf](
		ctx, s.caller, req.GetStationId(), clearcache.NewReq(),
	)
	if err != nil {
		return nil, err
	}

	return &pb.ClearCacheResponse{
		Status: pbconv.ProtoValue[pb.ClearCacheStatus](
			conf.Status(), clearCacheStatuses(),
		),
	}, nil
}

// DataTransfer sends DataTransfer.req (OCPP 1.6, section 5.6). vendorId,
// messageId and data pass through untouched, both ways.
func (s *Server) DataTransfer(
	ctx context.Context,
	req *pb.DataTransferRequest,
) (*pb.DataTransferResponse, error) {
	vendor, err := types.NewCiString255Type(req.GetVendorId())
	if err != nil {
		return nil, invalidArgument(fmt.Errorf("vendorId: %w", err))
	}

	var message *types.CiString50Type

	if req.MessageId != nil {
		id, err := types.NewCiString50Type(req.GetMessageId())
		if err != nil {
			return nil, invalidArgument(fmt.Errorf("messageId: %w", err))
		}

		message = &id
	}

	request := datatransfer.NewReq(datatransfer.ReqFields{
		VendorId:  vendor,
		MessageId: message,
		Data:      req.Data,
	})

	conf, err := send[datatransfer.Req, datatransfer.Conf](
		ctx, s.caller, req.GetStationId(), request,
	)
	if err != nil {
		return nil, err
	}

	return &pb.DataTransferResponse{
		Status: pbconv.DataTransferStatusProto(conf.Status()),
		Data:   conf.Data(),
	}, nil
}

// GetConfiguration sends GetConfiguration.req (OCPP 1.6, section 5.8).
func (s *Server) GetConfiguration(
	ctx context.Context,
	req *pb.GetConfigurationRequest,
) (*pb.GetConfigurationResponse, error) {
	keys := make([]types.CiString50Type, len(req.GetKey()))

	for index, text := range req.GetKey() {
		key, err := types.NewCiString50Type(text)
		if err != nil {
			return nil, invalidArgument(fmt.Errorf("key[%d]: %w", index, err))
		}

		keys[index] = key
	}

	request := getconfiguration.NewReq(getconfiguration.ReqFields{Key: keys})

	conf, err := send[getconfiguration.Req, getconfiguration.Conf](
		ctx, s.caller, req.GetStationId(), request,
	)
	if err != nil {
		return nil, err
	}

	return getConfigurationResponse(conf), nil
}

// RemoteStartTransaction sends RemoteStartTransaction.req (OCPP 1.6,
// section 5.11).
func (s *Server) RemoteStartTransaction(
	ctx context.Context,
	req *pb.RemoteStartTransactionRequest,
) (*pb.RemoteStartTransactionResponse, error) {
	request, err := remoteStartRequest(req)
	if err != nil {
		return nil, invalidArgument(err)
	}

	conf, err := send[remotestarttransaction.Req, remotestarttransaction.Conf](
		ctx, s.caller, req.GetStationId(), request,
	)
	if err != nil {
		return nil, err
	}

	return &pb.RemoteStartTransactionResponse{
		Status: pbconv.ProtoValue[pb.RemoteStartStopStatus](
			conf.Status(), remoteStartStopStatuses(),
		),
	}, nil
}

// RemoteStopTransaction sends RemoteStopTransaction.req (OCPP 1.6, section
// 5.12).
func (s *Server) RemoteStopTransaction(
	ctx context.Context,
	req *pb.RemoteStopTransactionRequest,
) (*pb.RemoteStopTransactionResponse, error) {
	transaction, err := pbconv.Integer(
		"transactionId", req.GetTransactionId(),
	)
	if err != nil {
		return nil, invalidArgument(err)
	}

	request := remotestoptransaction.NewReq(remotestoptransaction.ReqFields{
		TransactionId: transaction,
	})

	conf, err := send[remotestoptransaction.Req, remotestoptransaction.Conf](
		ctx, s.caller, req.GetStationId(), request,
	)
	if err != nil {
		return nil, err
	}

	return &pb.RemoteStopTransactionResponse{
		Status: pbconv.ProtoValue[pb.RemoteStartStopStatus](
			conf.Status(), remoteStartStopStatuses(),
		),
	}, nil
}

// Reset sends Reset.req (OCPP 1.6, section 5.14).
func (s *Server) Reset(
	ctx context.Context,
	req *pb.ResetRequest,
) (*pb.ResetResponse, error) {
	kind, err := pbconv.SpecValue("type", req.GetType(), resetTypes())
	if err != nil {
		return nil, invalidArgument(err)
	}

	request, err := reset.NewReq(reset.ReqFields{Type: kind})
	if err != nil {
		return nil, invalidArgument(err)
	}

	conf, err := send[reset.Req, reset.Conf](
		ctx, s.caller, req.GetStationId(), request,
	)
	if err != nil {
		return nil, err
	}

	return &pb.ResetResponse{
		Status: pbconv.ProtoValue[pb.ResetStatus](
			conf.Status(), resetStatuses(),
		),
	}, nil
}

// UnlockConnector sends UnlockConnector.req (OCPP 1.6, section 5.18).
func (s *Server) UnlockConnector(
	ctx context.Context,
	req *pb.UnlockConnectorRequest,
) (*pb.UnlockConnectorResponse, error) {
	connector, err := pbconv.Integer(connectorIDField, req.GetConnectorId())
	if err != nil {
		return nil, invalidArgument(err)
	}

	request, err := unlockconnector.NewReq(unlockconnector.ReqFields{
		ConnectorId: connector,
	})
	if err != nil {
		return nil, invalidArgument(err)
	}

	conf, err := send[unlockconnector.Req, unlockconnector.Conf](
		ctx, s.caller, req.GetStationId(), request,
	)
	if err != nil {
		return nil, err
	}

	return &pb.UnlockConnectorResponse{
		Status: pbconv.ProtoValue[pb.UnlockStatus](
			conf.Status(), unlockStatuses(),
		),
	}, nil
}

// remoteStartRequest builds RemoteStartTransaction.req (OCPP 1.6, section
// 6.33) from its proto request.
func remoteStartRequest(
	req *pb.RemoteStartTransactionRequest,
) (remotestarttransaction.Req, error) {
	connector, err := pbconv.OptionalInteger(connectorIDField, req.ConnectorId)
	if err != nil {
		return remotestarttransaction.Req{}, err
	}

	tag, err := pbconv.IdToken(idTagField, req.GetIdTag())
	if err != nil {
		return remotestarttransaction.Req{}, err
	}

	profile, err := pbconv.ChargingProfile(
		"chargingProfile", req.GetChargingProfile(),
	)
	if err != nil {
		return remotestarttransaction.Req{}, err
	}

	if profile != nil && profile.TransactionId() != nil {
		return remotestarttransaction.Req{}, errRemoteStartTransaction
	}

	return remotestarttransaction.NewReq(remotestarttransaction.ReqFields{
		ConnectorId:     connector,
		IdTag:           tag,
		ChargingProfile: profile,
	})
}

// getConfigurationResponse returns the proto form of GetConfiguration.conf
// (OCPP 1.6, section 6.24).
func getConfigurationResponse(
	conf getconfiguration.Conf,
) *pb.GetConfigurationResponse {
	known := make([]*pb.KeyValue, len(conf.ConfigurationKey()))

	for index, key := range conf.ConfigurationKey() {
		var value *string

		if key.Value() != nil {
			text := key.Value().Value()
			value = &text
		}

		known[index] = &pb.KeyValue{
			Key:      key.Key().Value(),
			Readonly: key.Readonly(),
			Value:    value,
		}
	}

	unknown := make([]string, len(conf.UnknownKey()))
	for i, key := range conf.UnknownKey() {
		unknown[i] = key.Value()
	}

	return &pb.GetConfigurationResponse{
		ConfigurationKey: known,
		UnknownKey:       unknown,
	}
}

// send sends request to the Charge Point through caller and returns its
// .conf, or a gRPC status error.
//
//nolint:ireturn // C is a type parameter, not an interface.
func send[R outbound.Request, C any](
	ctx context.Context,
	caller Caller,
	stationID string,
	request R,
) (C, error) {
	var zero C

	if stationID == "" {
		return zero, status.Error(codes.InvalidArgument, "stationId: empty")
	}

	uniqueID, err := ocpp16j.NewUniqueId(rand.Text())
	if err != nil {
		return zero, status.Errorf(codes.Internal, "uniqueId: %v", err)
	}

	call, err := outbound.NewCall(uniqueID, request)
	if err != nil {
		return zero, status.Errorf(codes.Internal, "call: %v", err)
	}

	answer, err := caller.Call(ctx, chargepoint.Identity(stationID), call)
	if err != nil {
		return zero, callFailed(err)
	}

	return confirmation[C](call.Action(), answer)
}

// confirmation reads the answer of the Charge Point as the .conf of action.
//
//nolint:ireturn // C is a type parameter, not an interface.
func confirmation[C any](action ocpp16j.Action, answer ocpp16j.Message) (
	C,
	error,
) {
	var zero C

	switch message := answer.(type) {
	case ocpp16j.CallResult:
		decoded, err := outbound.DecodeConf(action, message.Payload())
		if err != nil {
			return zero, status.Errorf(codes.Internal,
				"the Charge Point's %s.conf breaks the spec: %v", action, err)
		}

		conf, ok := decoded.(C)
		if !ok {
			return zero, status.Errorf(codes.Internal,
				"%s.conf decoded as %T", action, decoded)
		}

		return conf, nil
	case ocpp16j.CallError:
		return zero, callError(message)
	default:
		return zero, status.Errorf(codes.Internal,
			"the answer to %s is a %T", action, answer)
	}
}

// callError returns the Aborted status of a CALLERROR (OCPP-J 1.6, section
// 4.2.3), with a CallError detail.
func callError(message ocpp16j.CallError) error {
	detail := &pb.CallError{
		ErrorCode:        string(message.ErrorCode()),
		ErrorDescription: message.ErrorDescription(),
		ErrorDetails:     string(message.ErrorDetails()),
	}

	aborted := status.New(codes.Aborted, fmt.Sprintf(
		"the Charge Point answered CALLERROR %s", message.ErrorCode(),
	))

	withDetail, err := aborted.WithDetails(detail)
	if err != nil {
		return aborted.Err()
	}

	return withDetail.Err()
}

// callFailed returns the gRPC status of a failed Caller.Call.
func callFailed(err error) error {
	switch {
	case errors.Is(err, ErrInvalidCall):
		return invalidArgument(err)
	case errors.Is(err, ErrNotConnected):
		return status.Error(codes.Unavailable, err.Error())
	case errors.Is(err, ErrNoAnswer):
		return status.Error(codes.DeadlineExceeded, err.Error())
	case errors.Is(err, context.DeadlineExceeded),
		errors.Is(err, context.Canceled):
		return status.FromContextError(err).Err()
	default:
		return status.Errorf(codes.Internal, "call: %v", err)
	}
}

// invalidArgument returns the InvalidArgument status of a request that
// breaks the spec.
func invalidArgument(err error) error {
	return status.Error(codes.InvalidArgument, err.Error())
}
