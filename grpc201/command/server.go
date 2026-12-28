package command

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/evcorehq/ocpp/grpc201/internal/pbconv"
	"github.com/evcorehq/ocpp201j"
	pb "github.com/evcorehq/ocppapi/ocpp201/command"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

var (
	// ErrNotConnected is the error a [Caller] returns when the Charging
	// Station has no open connection. The server answers Unavailable at once:
	// a command to an offline station fails, and nothing is kept for later.
	ErrNotConnected = errors.New("command: Charging Station not connected")
	// ErrNoAnswer is the error a [Caller] returns when the Charging Station
	// sent no answer in time (Part 4, section 4.1.1). The server answers
	// DeadlineExceeded: the station may have run the command.
	ErrNoAnswer = errors.New("command: no answer from the Charging Station")
	// ErrInvalidCall is the error a [Caller] returns when it refuses to send
	// the CALL, because a value in it breaks the spec. The server answers
	// InvalidArgument.
	ErrInvalidCall = errors.New("command: invalid value in the CALL")
	// ErrNotAccepted is the error a [Caller] returns when it refuses to send
	// the CALL, because the CSMS has not accepted the Charging Station
	// (B02.FR.05 and B03.FR.03). The server answers FailedPrecondition.
	ErrNotAccepted = errors.New("command: Charging Station not accepted")
)

// Caller sends a CALL to a connected Charging Station and waits for its
// answer. The core implements it on the station's session: one CALL in flight
// at a time, and the session's own timeout (Part 4, section 4.1.1).
type Caller interface {
	// Call sends call to the Charging Station and returns its answer: an
	// ocpp201j.CallResult or an ocpp201j.CallError with the message ID of
	// call.
	//
	// The error must be, or wrap, one of these:
	//   - ErrNotConnected: the Charging Station has no open connection, and
	//     nothing was sent.
	//   - ErrInvalidCall: a value in call breaks the spec, and nothing was
	//     sent.
	//   - ErrNoAnswer: the Charging Station sent no answer in time.
	//   - ctx.Err(): ctx ended first.
	//
	// The server answers Internal to any other error.
	Call(
		ctx context.Context,
		station ocpp201j.ChargingStationIdentity,
		call ocpp201j.Call,
	) (ocpp201j.Message, error)
}

// Server is the CommandService of OCPP 2.0.1.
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
		UnimplementedCommandServiceServer: pb.
			UnimplementedCommandServiceServer{},
		caller: caller,
	}
}

// command is a request of the Command API.
type command interface {
	proto.Message
	// GetStationId returns the identity of the Charging Station.
	GetStationId() string
}

// send sends the command with the Action to the Charging Station, and sets
// answer from its response. Q and R are the request and the response of the
// spec. It returns answer, or a gRPC status error.
//
//nolint:ireturn // A is a type parameter, not an interface.
func send[
	Q ocpp201j.RequestPayload,
	R ocpp201j.ResponsePayload,
	A proto.Message,
](
	ctx context.Context,
	caller Caller,
	action ocpp201j.Action,
	request command,
	answer A,
) (A, error) {
	var none A

	station, call, err := newCall[Q](action, request)
	if err != nil {
		return none, status.Error(codes.InvalidArgument, err.Error())
	}

	message, err := caller.Call(ctx, station, call)
	if err != nil {
		return none, callFailed(err)
	}

	if refused, ok := message.(ocpp201j.CallError); ok {
		return none, callError(refused)
	}

	err = readResult[R](message, answer)
	if err != nil {
		return none, status.Errorf(codes.Internal,
			"the Charging Station's %s response: %v", action, err)
	}

	return answer, nil
}

// newCall returns the CALL for a command, checked against the spec, and the
// Charging Station it goes to.
func newCall[Q ocpp201j.RequestPayload](
	action ocpp201j.Action,
	request command,
) (ocpp201j.ChargingStationIdentity, ocpp201j.Call, error) {
	station, err := identityOf(request)
	if err != nil {
		return station, ocpp201j.Call{}, err
	}

	payload, err := payloadOf[Q](request)
	if err != nil {
		return station, ocpp201j.Call{}, err
	}

	messageId, err := ocpp201j.NewMessageId(rand.Text())
	if err != nil {
		// Unreachable: the text has 26 characters.
		return station, ocpp201j.Call{}, fmt.Errorf("messageId: %w", err)
	}

	call, err := ocpp201j.NewCall(messageId, action, payload)
	if err != nil {
		// Unreachable: the Payload is a JSON object.
		return station, call, fmt.Errorf("call: %w", err)
	}

	return station, call, nil
}

func identityOf(
	request command,
) (ocpp201j.ChargingStationIdentity, error) {
	if request.GetStationId() == "" {
		return ocpp201j.ChargingStationIdentity{}, errNoStation
	}

	station, err := ocpp201j.NewChargingStationIdentity(request.GetStationId())
	if err != nil {
		return station, fmt.Errorf("stationId: %w", err)
	}

	return station, nil
}

// errNoStation reports a command without a station id.
var errNoStation = errors.New("stationId: empty")

// payloadOf returns the Payload of a command, checked against the spec.
func payloadOf[Q ocpp201j.RequestPayload](
	request command,
) (json.RawMessage, error) {
	payload, err := pbconv.ToJSON(request)
	if err != nil {
		return nil, err
	}

	_, err = ocpp201j.DecodeRequest[Q](payload)
	if err != nil {
		return nil, err
	}

	return payload, nil
}

// readResult sets answer from the CALLRESULT in message, checked against the
// spec.
func readResult[R ocpp201j.ResponsePayload](
	message ocpp201j.Message,
	answer proto.Message,
) error {
	result, ok := message.(ocpp201j.CallResult)
	if !ok {
		return fmt.Errorf("%w: %T", errNoResult, message)
	}

	response, err := ocpp201j.DecodeResponse[R](result.Payload())
	if err != nil {
		return err
	}

	payload, err := ocpp201j.EncodeResponse(response)
	if err != nil {
		return err
	}

	return pbconv.FromJSON(payload, answer)
}

// errNoResult reports a Caller that returned another message than an answer.
var errNoResult = errors.New("not a CALLRESULT")

// callError returns the Aborted status of a CALLERROR (Part 4, section
// 4.2.3), with a CallError detail.
func callError(message ocpp201j.CallError) error {
	aborted := status.New(codes.Aborted, fmt.Sprintf(
		"the Charging Station answered CALLERROR %s", message.ErrorCode(),
	))

	withDetail, err := aborted.WithDetails(&pb.CallError{
		ErrorCode:        message.ErrorCode().String(),
		ErrorDescription: message.ErrorDescription(),
		ErrorDetails:     string(message.ErrorDetails()),
	})
	if err != nil {
		// Unreachable: the detail is a valid message.
		return aborted.Err()
	}

	return withDetail.Err()
}

// callFailed returns the gRPC status of a failed Caller.Call.
func callFailed(err error) error {
	switch {
	case errors.Is(err, ErrInvalidCall):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, ErrNotAccepted):
		return status.Error(codes.FailedPrecondition, err.Error())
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
