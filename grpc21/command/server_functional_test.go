//go:build !unit && !integration

package command_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/evcorehq/ocpp/grpc21/command"
	"github.com/evcorehq/ocpp/grpc21/internal/pbconv"
	"github.com/evcorehq/ocpp/grpc21/internal/testutil"
	"github.com/evcorehq/ocpp21j"
	pb "github.com/evcorehq/ocppapi/ocpp21/command"
	"github.com/evcorehq/ocppapi/ocpp21/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

const (
	// root is the path to the root of the module.
	root = ".."
	// stationId is the station of the commands.
	stationId = "CS001"
)

const (
	price         = "1.5"
	transactionId = "A1"
	// tooLong is more than the 36 characters of a transactionId.
	tooLong = 40
	// unknownType is no value of the enumeration.
	unknownType = 99
)

var errBroken = errors.New("broken")

// answerFunc answers a CALL as a Charging Station does.
type answerFunc func(call ocpp21j.Call) (ocpp21j.Message, error)

// Call implements command.Caller.
//
//nolint:ireturn // The answer is a CallResult or a CallError.
func (a answerFunc) Call(
	_ context.Context,
	station ocpp21j.ChargingStationIdentity,
	call ocpp21j.Call,
) (ocpp21j.Message, error) {
	if station.Value() != stationId {
		return nil, command.ErrNotConnected
	}

	return a(call)
}

// result answers every CALL with the payload.
func result(payload json.RawMessage) answerFunc {
	return func(call ocpp21j.Call) (ocpp21j.Message, error) {
		return ocpp21j.NewCallResult(call.MessageId(), payload)
	}
}

// Every command sends the CALL of the spec with all its fields, and returns
// all the fields of the response.
func TestServer_everyCommand(t *testing.T) {
	t.Parallel()

	for _, method := range pb.CommandService_ServiceDesc.Methods {
		t.Run(method.MethodName, func(t *testing.T) {
			t.Parallel()

			request := testutil.Payload(t, root, method.MethodName+"Request")
			response := testutil.Payload(t, root, method.MethodName+"Response")

			answer, err := method.Handler(
				command.NewServer(expects(
					t, method.MethodName, request.Full, response.Full,
				)),
				t.Context(),
				func(into any) error { return fill(into, request.Full) }, nil,
			)
			testutil.NoError(t, err)

			got, err := toJSON(answer)
			testutil.NoError(t, err)

			testutil.CheckJSON(t, got, response.Full)
		})
	}
}

// expects answers with response, and fails the test unless the CALL has the
// Action and the request.
func expects(
	t *testing.T,
	action string,
	request, response json.RawMessage,
) answerFunc {
	t.Helper()

	return func(call ocpp21j.Call) (ocpp21j.Message, error) {
		if call.Action().String() != action {
			t.Errorf("sent %s", call.Action())
		}

		testutil.CheckJSON(t, call.Payload(), request)

		return result(response)(call)
	}
}

// fill sets the request of a command from the payload of the spec.
func fill(into any, payload json.RawMessage) error {
	request, ok := into.(proto.Message)
	if !ok {
		return errBroken
	}

	err := pbconv.FromJSON(payload, request)
	if err != nil {
		return err
	}

	message := request.ProtoReflect()
	message.Set(message.Descriptor().Fields().ByName("station_id"),
		protoreflect.ValueOfString(stationId))

	return nil
}

func toJSON(answer any) (json.RawMessage, error) {
	message, ok := answer.(proto.Message)
	if !ok {
		return nil, errBroken
	}

	return pbconv.ToJSON(message)
}

func reset(
	t *testing.T,
	answer answerFunc,
	station string,
) (*pb.ResetResponse, error) {
	t.Helper()

	//nolint:wrapcheck // the test reads the status
	return command.NewServer(answer).Reset(t.Context(), &pb.ResetRequest{
		StationId:  station,
		Type:       types.ResetEnumType_RESET_ENUM_TYPE_IMMEDIATE,
		EvseId:     nil,
		CustomData: nil,
	})
}

func TestServer_failures(t *testing.T) {
	t.Parallel()

	fails := func(err error) answerFunc {
		return func(ocpp21j.Call) (ocpp21j.Message, error) {
			return nil, err
		}
	}

	for name, test := range map[string]struct {
		answer  answerFunc
		station string
		want    codes.Code
	}{
		"no station":       {fails(nil), "", codes.InvalidArgument},
		"invalid identity": {fails(nil), "CS:1", codes.InvalidArgument},
		"offline":          {fails(nil), "CS999", codes.Unavailable},
		"invalid call": {
			fails(command.ErrInvalidCall), stationId, codes.InvalidArgument,
		},
		"not accepted": {
			fails(command.ErrNotAccepted), stationId,
			codes.FailedPrecondition,
		},
		"no answer": {
			fails(command.ErrNoAnswer), stationId, codes.DeadlineExceeded,
		},
		"canceled": {fails(context.Canceled), stationId, codes.Canceled},
		"broken":   {fails(errBroken), stationId, codes.Internal},
		"no message": {
			fails(nil), stationId, codes.Internal,
		},
		"response breaks the spec": {
			result(json.RawMessage(`{"status":"Maybe"}`)), stationId,
			codes.Internal,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := reset(t, test.answer, test.station)
			if status.Code(err) != test.want {
				t.Errorf("got %v, want %s", err, test.want)
			}
		})
	}
}

// Part 4, section 4.2.3: the CSMS gets the CALLERROR of the station.
func TestServer_callError(t *testing.T) {
	t.Parallel()

	_, err := reset(t, func(call ocpp21j.Call) (ocpp21j.Message, error) {
		return ocpp21j.NewCallError(
			call.MessageId(), ocpp21j.ErrorCodeNotSupported, "no",
			json.RawMessage(`{"a":1}`),
		)
	}, stationId)

	failed := status.Convert(err)
	if failed.Code() != codes.Aborted {
		t.Errorf("got %v, want Aborted", err)
	}

	var details []string

	for _, given := range failed.Details() {
		detail, ok := given.(*pb.CallError)
		if ok {
			details = append(details, detail.GetErrorCode(),
				detail.GetErrorDescription(), detail.GetErrorDetails())
		}
	}

	want := []string{"NotSupported", "no", `{"a":1}`}
	if !slices.Equal(details, want) {
		t.Errorf("got %q, want %q", details, want)
	}
}

func cost(
	total, transaction string,
	customData *string,
) *pb.CostUpdatedRequest {
	return &pb.CostUpdatedRequest{
		StationId: stationId, TotalCost: total, TransactionId: transaction,
		CustomData: customData,
	}
}

// A request that breaks the spec is refused before anything is sent.
func TestServer_invalidRequest(t *testing.T) {
	t.Parallel()

	server := command.NewServer(answerFunc(
		func(ocpp21j.Call) (ocpp21j.Message, error) {
			t.Error("sent a CALL")

			return nil, errBroken
		},
	))

	for name, request := range map[string]*pb.CostUpdatedRequest{
		"no decimal":     cost("a lot", transactionId, nil),
		"too long":       cost(price, strings.Repeat("A", tooLong), nil),
		"no custom data": cost(price, transactionId, new("{")),
		"no vendorId":    cost(price, transactionId, new("{}")),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := server.CostUpdated(t.Context(), request)
			if status.Code(err) != codes.InvalidArgument {
				t.Errorf("got %v, want InvalidArgument", err)
			}
		})
	}

	_, err := server.Reset(t.Context(), &pb.ResetRequest{
		StationId: stationId, Type: unknownType, EvseId: nil, CustomData: nil,
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("unknown type: got %v, want InvalidArgument", err)
	}
}

// EnterService and Gradients exist only as default controls (R04.FR.14), so
// the server refuses them as scheduled controls before anything is sent.
func TestServer_SetDERControl_defaultOnly(t *testing.T) {
	t.Parallel()

	server := command.NewServer(answerFunc(
		func(ocpp21j.Call) (ocpp21j.Message, error) {
			t.Error("sent a CALL")

			return nil, errBroken
		},
	))

	for _, controlType := range []types.DERControlEnumType{
		types.DERControlEnumType_DER_CONTROL_ENUM_TYPE_ENTER_SERVICE,
		types.DERControlEnumType_DER_CONTROL_ENUM_TYPE_GRADIENTS,
	} {
		t.Run(controlType.String(), func(t *testing.T) {
			t.Parallel()

			request := new(pb.SetDERControlRequest)
			request.StationId = stationId
			request.ControlId = "C1"
			request.ControlType = controlType

			_, err := server.SetDERControl(t.Context(), request)
			if status.Code(err) != codes.InvalidArgument ||
				!strings.Contains(err.Error(), "R04.FR.14") {
				t.Errorf("got %v, want InvalidArgument by R04.FR.14", err)
			}
		})
	}
}
