package command

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"

	"github.com/evcorehq/ocpp/internal/fault"
	pb "github.com/evcorehq/ocppapi/command"
	"github.com/evcorehq/ocppapi/translate"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

var (
	// ErrNotConnected is the error a [Caller] returns when the station has no
	// open connection. The server answers Unavailable at once: a command to an
	// offline station fails, and nothing is kept for later.
	ErrNotConnected = errors.New("command: station not connected")
	// ErrNotSent is the error a [Caller] returns when the CALL had no turn on
	// the connection in time, because an earlier one waits for its answer
	// (OCPP-J section 4.1.1). The server answers Unavailable: nothing was sent.
	ErrNotSent = errors.New("command: not sent in time")
	// ErrNoAnswer is the error a [Caller] returns when the station sent no
	// answer in time (OCPP-J section 4.1.1), or its connection closed before
	// it answered. The server answers DeadlineExceeded: the station may have
	// run the command.
	ErrNoAnswer = errors.New("command: no answer from the station")
	// ErrInvalidAnswer is the error a [Caller] returns when the answer of the
	// station is no valid OCPP-J message (OCPP-J section 4.2). The server
	// answers Internal: the station may have run the command.
	ErrInvalidAnswer = errors.New(
		"command: the answer of the station breaks the spec",
	)
	// ErrInvalidCall is the error a [Caller] returns when it refuses to send
	// the CALL, because a value in it breaks the spec. The server answers
	// InvalidArgument.
	ErrInvalidCall = errors.New("command: invalid value in the CALL")
	// ErrNotAccepted is the error a [Caller] returns when it refuses to send
	// the CALL, because the CSMS has not accepted the station (OCPP 2.0.1 and
	// 2.1, B02.FR.05 and B03.FR.03). The server answers FailedPrecondition.
	ErrNotAccepted = errors.New("command: station not accepted")
	// ErrAlreadyAccepted is the error a [Caller] returns when it refuses to ask
	// for a BootNotification.req, because the CSMS has accepted the station
	// (OCPP 1.6 errata v4.0, item 3.40). The server answers FailedPrecondition.
	ErrAlreadyAccepted = errors.New("command: station already accepted")
	// ErrTooManyPasswords is the error a [Caller] returns when it refuses to
	// send a new password, because the station has not answered the last ones.
	// It can have stored any of them (OCPP 1.6 Security Whitepaper, OCPP 2.0.1
	// and 2.1, A01.FR.03). The server answers FailedPrecondition.
	ErrTooManyPasswords = errors.New(
		"command: too many passwords wait for the answer of the station",
	)
)

// Caller sends a CALL to a connected station and waits for its answer. The core
// implements it on the session of the station: one CALL in flight at a time,
// and the timeout of the session (OCPP-J section 4.1.1).
type Caller interface {
	// Version returns the OCPP version that the station speaks: the one of
	// its open WebSocket connection. The error wraps [ErrNotConnected] when
	// the station has none.
	Version(
		ctx context.Context, stationID string,
	) (translate.Version, error)
	// Call sends frame, a CALL of the OCPP version, to the station. It
	// returns the frame that answers it: a CALLRESULT or a CALLERROR with
	// the same message ID.
	//
	// The error must be, or wrap, one of these:
	//   - ErrNotConnected: the station has no open connection with the
	//     version, and nothing was sent.
	//   - ErrInvalidCall: a value in the CALL breaks the spec, and nothing
	//     was sent.
	//   - ErrNotAccepted: the CSMS has not accepted the station, and nothing
	//     was sent.
	//   - ErrAlreadyAccepted: the CSMS has accepted the station, and nothing
	//     was sent.
	//   - ErrTooManyPasswords: the station has not answered the last new
	//     passwords, and nothing was sent.
	//   - ErrNotSent: the CALL had no turn in time, and nothing was sent.
	//   - ErrNoAnswer: the CALL went out, and the station sent no answer in
	//     time, or its connection closed first.
	//   - ErrInvalidAnswer: the CALL went out, and the answer of the station
	//     is no valid OCPP-J message.
	//   - ctx.Err(): ctx ended first.
	//
	// The server answers Internal to any other error.
	Call(
		ctx context.Context,
		stationID string,
		version translate.Version,
		frame []byte,
	) ([]byte, error)
}

// Server is the CommandService: one method for each command, for the stations
// of every OCPP version.
//
// A Server is safe for concurrent use when its Caller is.
type Server struct {
	pb.UnimplementedCommandServiceServer

	sender sender
}

// NewServer returns a Server that sends each command through caller. Register
// it with pb.RegisterCommandServiceServer.
func NewServer(caller Caller) *Server {
	return &Server{
		UnimplementedCommandServiceServer: pb.
			UnimplementedCommandServiceServer{},
		sender: sender{caller: caller, dialects: dialects()},
	}
}

// sender sends the commands of a Server.
type sender struct {
	caller   Caller
	dialects map[translate.Version]dialect
}

// command is a request of the Command API.
type command interface {
	proto.Message
	// GetStationId returns the identity of the station.
	GetStationId() string
}

// send sends the command to the station and returns response, set from the
// answer of the station, or a gRPC status error.
//
//nolint:ireturn // R is a type parameter, not an interface.
func send[R proto.Message](
	ctx context.Context,
	sender sender,
	request command,
	response R,
) (R, error) {
	err := sender.send(ctx, request, response)
	if err != nil {
		var none R

		return none, err
	}

	return response, nil
}

// send sends the command in the OCPP version of the station, and sets response
// from its answer.
func (s sender) send(
	ctx context.Context,
	request command,
	response proto.Message,
) error {
	stationID := request.GetStationId()
	if stationID == "" {
		return status.Error(codes.InvalidArgument, "stationId: empty")
	}

	version, err := s.caller.Version(ctx, stationID)
	if err != nil {
		return callFailed(err)
	}

	spoken, known := s.dialects[version]
	if !known {
		return callFailed(fmt.Errorf("%w: %q", errVersion, version))
	}

	call, err := translate.New(version, request)
	if err != nil {
		return refused(err)
	}

	// A test sends every message that translate knows, so messages has it.
	frame, err := spoken.messages[call.Action].frame(rand.Text(), call.Payload)
	if err != nil {
		return refused(err)
	}

	frame, err = s.caller.Call(ctx, stationID, version, frame)
	if err != nil {
		return callFailed(err)
	}

	return spoken.read(frame, call, response)
}

// read sets response from the answer of the station to call.
func (d dialect) read(
	frame []byte,
	call *translate.Call,
	response proto.Message,
) error {
	payload, callError, err := d.answer(frame)
	if callError != nil {
		return aborted(callError)
	}

	if err == nil {
		err = d.messages[call.Action].check(call.Payload, payload)
	}

	if err == nil {
		err = call.Response(payload, response)
	}

	if err != nil {
		return statusOf(codes.Internal,
			fmt.Errorf("the station's answer to %s: %w", call.Action, err))
	}

	return nil
}

// refused returns the status of a command that the OCPP version of the station
// cannot express. Nothing was sent.
func refused(err error) error {
	if errors.Is(err, translate.ErrAction) {
		return statusOf(codes.FailedPrecondition, err)
	}

	return statusOf(codes.InvalidArgument, err)
}

// A status goes out in the header fields of the answer, and many gRPC clients
// take 8 KiB of them. A longer status would reach them as INTERNAL.
const (
	maxText    = 1 << 10
	maxDetails = 4 << 10
)

// noDetails is the errorDetails of a CALLERROR without details.
const noDetails = "{}"

// statusOf returns a status with the text of err.
func statusOf(code codes.Code, err error) error {
	return status.Error(code, cut(err.Error()))
}

// cut returns the first characters of text, up to maxText bytes.
func cut(text string) string {
	if len(text) <= maxText {
		return text
	}

	return strings.ToValidUTF8(text[:maxText], "") + "…"
}

// aborted returns the status of a CALLERROR (OCPP-J section 4.2.3), with the
// CALLERROR as its detail.
func aborted(callError *pb.CallError) error {
	callError.ErrorDescription = cut(callError.GetErrorDescription())
	if len(callError.GetErrorDetails()) > maxDetails {
		callError.ErrorDetails = noDetails
	}

	failed := status.New(codes.Aborted,
		"the station answered CALLERROR "+callError.GetErrorCode())

	withDetail, err := failed.WithDetails(callError)
	if err != nil {
		// Unreachable: the detail is a valid message.
		return failed.Err()
	}

	return withDetail.Err()
}

// refusalCode is the status code of an error that the CSMS can act on.
type refusalCode struct {
	refusal error
	code    codes.Code
}

// refusalCodes returns the status codes of the errors of a [Caller]. For an
// error that wraps several of them, the first one counts.
func refusalCodes() []refusalCode {
	return []refusalCode{
		{ErrInvalidCall, codes.InvalidArgument},
		{ErrNotAccepted, codes.FailedPrecondition},
		{ErrAlreadyAccepted, codes.FailedPrecondition},
		{ErrTooManyPasswords, codes.FailedPrecondition},
		{ErrNotConnected, codes.Unavailable},
		{ErrNotSent, codes.Unavailable},
		{ErrNoAnswer, codes.DeadlineExceeded},
	}
}

// callRefused returns the status of err, which wraps refusal.
//
// The core can also fail while it refuses a CALL. The text of err then has the
// one of that fault on a line of its own, and can name the address and the user
// of the database. The caller gets the text of refusal. For an ErrInvalidCall
// it gets the first line of err, which says what the spec does not allow.
func callRefused(err, refusal error, code codes.Code) error {
	text := refusal.Error()
	reason, _, failed := strings.Cut(err.Error(), "\n")

	if errors.Is(refusal, ErrInvalidCall) {
		text = cut(reason)
	}

	if !failed {
		return status.Error(code, text)
	}

	return fault.New(err, code, text)
}

// callFailed returns the status of a Caller that failed.
func callFailed(err error) error {
	for _, each := range refusalCodes() {
		if errors.Is(err, each.refusal) {
			return callRefused(err, each.refusal, each.code)
		}
	}

	if errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, context.Canceled) {
		return fault.Ended(err) //nolint:wrapcheck // it is a status
	}

	text := "the core failed"
	if errors.Is(err, ErrInvalidAnswer) {
		// The station failed, not the core. The log gets what is wrong.
		text = ErrInvalidAnswer.Error()
	}

	return fault.New(fmt.Errorf("call: %w", err), codes.Internal, text)
}
