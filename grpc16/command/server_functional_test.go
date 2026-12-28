//go:build !unit && !integration

package command_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/evcorehq/ocpp/grpc16/command"
	"github.com/evcorehq/ocpp16/chargepoint"
	"github.com/evcorehq/ocpp16j"
	pb "github.com/evcorehq/ocppapi/ocpp16/command"
	pbtypes "github.com/evcorehq/ocppapi/ocpp16/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

const (
	// station is the Charge Point identity of every test.
	station = "CP001"
	// accepted is the payload of a .conf with status Accepted.
	accepted = `{"status":"Accepted"}`
	// rejected is the payload of a .conf with status Rejected.
	rejected = `{"status":"Rejected"}`
	// idTag is the idTag of the transaction tests.
	idTag = "04A2B3C4"
	// heartbeatKey is a configuration key of OCPP 1.6, section 9.1.
	heartbeatKey = "HeartbeatInterval"
	// connector and transaction are the ids of the tests.
	connector   = 1
	transaction = 42
	// mainController is connector 0: the whole Charge Point.
	mainController = 0
	// none is the length of an empty list.
	none = 0
	// onlyOne is the number of calls, and of details, a test expects.
	onlyOne = 1
	// first is the index of the only call or detail.
	first = 0
	// tooLong is one character more than a CiString20 (section 7.15).
	tooLong = 21
)

// The enum values of the tests.
const (
	inoperative   = pb.AvailabilityType_AVAILABILITY_TYPE_INOPERATIVE
	scheduled     = pb.AvailabilityStatus_AVAILABILITY_STATUS_SCHEDULED
	rebootNeeded  = pb.ConfigurationStatus_CONFIGURATION_STATUS_REBOOT_REQUIRED
	cacheRejected = pb.ClearCacheStatus_CLEAR_CACHE_STATUS_REJECTED
	transferOK    = pbtypes.DataTransferStatus_DATA_TRANSFER_STATUS_ACCEPTED
	startAccepted = pb.RemoteStartStopStatus_REMOTE_START_STOP_STATUS_ACCEPTED
	stopRejected  = pb.RemoteStartStopStatus_REMOTE_START_STOP_STATUS_REJECTED
	resetAccepted = pb.ResetStatus_RESET_STATUS_ACCEPTED
	noLock        = pb.UnlockStatus_UNLOCK_STATUS_NOT_SUPPORTED
	txProfile     = pbtypes.
			ChargingProfilePurposeType_CHARGING_PROFILE_PURPOSE_TYPE_TX_PROFILE
	relative = pbtypes.
			ChargingProfileKindType_CHARGING_PROFILE_KIND_TYPE_RELATIVE
	amperes = pbtypes.ChargingRateUnitType_CHARGING_RATE_UNIT_TYPE_A
	noKind  = pbtypes.RecurrencyKindType_RECURRENCY_KIND_TYPE_UNSPECIFIED
)

// errQueueDown is a failure of the Caller that is not a spec answer.
var errQueueDown = errors.New("queue down")

// fakeStation answers each Call with one scripted reply and records the Call.
type fakeStation struct {
	reply   string
	failure error
	errored bool
	calls   []ocpp16j.Call
	targets []chargepoint.Identity
}

// Call records call and answers with the scripted reply: a CALLRESULT with
// reply as Payload, a CALLERROR NotImplemented, or failure.
//
//nolint:ireturn // The Caller port returns the ocpp16j.Message interface.
func (f *fakeStation) Call(
	ctx context.Context,
	chargePoint chargepoint.Identity,
	call ocpp16j.Call,
) (ocpp16j.Message, error) {
	f.calls = append(f.calls, call)
	f.targets = append(f.targets, chargePoint)

	if f.failure != nil {
		return nil, f.failure
	}

	err := ctx.Err()
	if err != nil {
		return nil, fmt.Errorf("fake station: %w", err)
	}

	if f.errored {
		return ocpp16j.NewCallError(call.UniqueId(),
			ocpp16j.ErrorCodeNotImplemented, "no", json.RawMessage(`{}`))
	}

	return ocpp16j.NewCallResult(call.UniqueId(), json.RawMessage(f.reply))
}

// newStation returns a fake station that answers with reply.
func newStation(reply string) *fakeStation {
	return &fakeStation{
		reply:   reply,
		failure: nil,
		errored: false,
		calls:   nil,
		targets: nil,
	}
}

// sent returns the Action and the Payload of the only Call the station got.
func (f *fakeStation) sent(t *testing.T) wire {
	t.Helper()

	if len(f.calls) != onlyOne {
		t.Fatalf("station got %d calls, want 1", len(f.calls))
	}

	if f.targets[first] != station {
		t.Errorf("call went to %q, want %q", f.targets[first], station)
	}

	return wire{
		action:  string(f.calls[first].Action()),
		payload: string(f.calls[first].Payload()),
	}
}

// wire is the Action and the Payload of a Call.
type wire struct {
	action  string
	payload string
}

// operation is one RPC of the Command API with its expected wire form.
type operation struct {
	call    func(*command.Server) (proto.Message, error)
	action  string
	payload string
	reply   string
	want    proto.Message
}

// connectorID is a connector of the tests.
func connectorID() *int32 {
	return new(int32(connector))
}

// operations lists each operation of chapter 5 and of the Security
// Whitepaper with a request, the
// .req it must send (chapter 6) and the station's .conf.
func operations(ctx context.Context) map[string]operation {
	all := availabilityOperations(ctx)
	maps.Copy(all, dataOperations(ctx))
	maps.Copy(all, transactionOperations(ctx))
	maps.Copy(all, reservationOperations(ctx))
	maps.Copy(all, localListOperations(ctx))
	maps.Copy(all, maintenanceOperations(ctx))
	maps.Copy(all, profileOperations(ctx))
	maps.Copy(all, clearOperations(ctx))
	maps.Copy(all, compositeOperations(ctx))
	maps.Copy(all, certificateOperations(ctx))
	maps.Copy(all, renewalOperations(ctx))
	maps.Copy(all, signedOperations(ctx))

	return all
}

// availabilityOperations lists ChangeAvailability, ChangeConfiguration and
// ClearCache.
func availabilityOperations(ctx context.Context) map[string]operation {
	return map[string]operation{
		"ChangeAvailability": {
			call: func(server *command.Server) (proto.Message, error) {
				request := &pb.ChangeAvailabilityRequest{
					StationId:   station,
					ConnectorId: mainController,
					Type:        inoperative,
				}

				return server.ChangeAvailability(ctx, request)
			},
			action:  "ChangeAvailability",
			payload: `{"connectorId":0,"type":"Inoperative"}`,
			reply:   `{"status":"Scheduled"}`,
			want: &pb.ChangeAvailabilityResponse{
				Status: scheduled,
			},
		},
		"ChangeConfiguration": {
			call: func(server *command.Server) (proto.Message, error) {
				request := &pb.ChangeConfigurationRequest{
					StationId: station,
					Key:       heartbeatKey,
					Value:     "300",
				}

				return server.ChangeConfiguration(ctx, request)
			},
			action:  "ChangeConfiguration",
			payload: `{"key":"HeartbeatInterval","value":"300"}`,
			reply:   `{"status":"RebootRequired"}`,
			want: &pb.ChangeConfigurationResponse{
				Status: rebootNeeded,
			},
		},
		"ClearCache": {
			call: func(server *command.Server) (proto.Message, error) {
				request := &pb.ClearCacheRequest{StationId: station}

				return server.ClearCache(ctx, request)
			},
			action:  "ClearCache",
			payload: `{}`,
			reply:   rejected,
			want: &pb.ClearCacheResponse{
				Status: cacheRejected,
			},
		},
	}
}

// dataOperations lists DataTransfer, GetConfiguration and
// RemoteStartTransaction.
func dataOperations(ctx context.Context) map[string]operation {
	data := `{"a":1}`

	return map[string]operation{
		"DataTransfer": {
			call: func(server *command.Server) (proto.Message, error) {
				return server.DataTransfer(ctx, &pb.DataTransferRequest{
					StationId: station,
					VendorId:  "com.example",
					MessageId: new("price"),
					Data:      &data,
				})
			},
			action: "DataTransfer",
			payload: `{"vendorId":"com.example","messageId":"price",` +
				`"data":"{\"a\":1}"}`,
			reply: `{"status":"Accepted","data":"ok"}`,
			want: &pb.DataTransferResponse{
				Status: transferOK,
				Data:   new("ok"),
			},
		},
		"GetConfiguration": {
			call: func(server *command.Server) (proto.Message, error) {
				return server.GetConfiguration(ctx, &pb.GetConfigurationRequest{
					StationId: station,
					Key:       []string{heartbeatKey, "Foo"},
				})
			},
			action:  "GetConfiguration",
			payload: `{"key":["HeartbeatInterval","Foo"]}`,
			reply: `{"configurationKey":[{"key":"HeartbeatInterval",` +
				`"readonly":false,"value":"300"}],"unknownKey":["Foo"]}`,
			want: &pb.GetConfigurationResponse{
				ConfigurationKey: []*pb.KeyValue{{
					Key:      heartbeatKey,
					Readonly: false,
					Value:    new("300"),
				}},
				UnknownKey: []string{"Foo"},
			},
		},
		"RemoteStartTransaction": {
			call: func(server *command.Server) (proto.Message, error) {
				request := &pb.RemoteStartTransactionRequest{
					StationId:       station,
					ConnectorId:     connectorID(),
					IdTag:           idTag,
					ChargingProfile: nil,
				}

				return server.RemoteStartTransaction(ctx, request)
			},
			action:  "RemoteStartTransaction",
			payload: `{"connectorId":1,"idTag":"04A2B3C4"}`,
			reply:   accepted,
			want: &pb.RemoteStartTransactionResponse{
				Status: startAccepted,
			},
		},
	}
}

// transactionOperations lists RemoteStopTransaction, Reset and
// UnlockConnector.
func transactionOperations(ctx context.Context) map[string]operation {
	return map[string]operation{
		"RemoteStopTransaction": {
			call: func(server *command.Server) (proto.Message, error) {
				request := &pb.RemoteStopTransactionRequest{
					StationId:     station,
					TransactionId: transaction,
				}

				return server.RemoteStopTransaction(ctx, request)
			},
			action:  "RemoteStopTransaction",
			payload: `{"transactionId":42}`,
			reply:   rejected,
			want: &pb.RemoteStopTransactionResponse{
				Status: stopRejected,
			},
		},
		"Reset": {
			call: func(server *command.Server) (proto.Message, error) {
				return server.Reset(ctx, &pb.ResetRequest{
					StationId: station,
					Type:      pb.ResetType_RESET_TYPE_SOFT,
				})
			},
			action:  "Reset",
			payload: `{"type":"Soft"}`,
			reply:   accepted,
			want: &pb.ResetResponse{
				Status: resetAccepted,
			},
		},
		"UnlockConnector": {
			call: func(server *command.Server) (proto.Message, error) {
				return server.UnlockConnector(ctx, &pb.UnlockConnectorRequest{
					StationId:   station,
					ConnectorId: connector,
				})
			},
			action:  "UnlockConnector",
			payload: `{"connectorId":1}`,
			reply:   `{"status":"NotSupported"}`,
			want: &pb.UnlockConnectorResponse{
				Status: noLock,
			},
		},
	}
}

// checkOperation runs one RPC against a fake station and checks the .req it
// sent and the response it returned.
func checkOperation(t *testing.T, want operation) {
	t.Helper()

	fake := newStation(want.reply)

	got, err := want.call(command.NewServer(fake))
	if err != nil {
		t.Fatal(err)
	}

	sent := fake.sent(t)
	if sent.action != want.action || sent.payload != want.payload {
		t.Errorf("sent %s %s, want %s %s",
			sent.action, sent.payload, want.action, want.payload)
	}

	if !proto.Equal(got, want.want) {
		t.Errorf("response = %v, want %v", got, want.want)
	}
}

// Each RPC sends the .req of its operation (OCPP 1.6, chapter 6) with the
// spec's Action, and returns the station's .conf as typed data.
func TestServer_operations(t *testing.T) {
	t.Parallel()

	for name, want := range operations(t.Context()) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checkOperation(t, want)
		})
	}
}

// A command to a Charge Point that is not connected fails at once with
// Unavailable.
func TestServer_notConnected(t *testing.T) {
	t.Parallel()

	fake := newStation(accepted)
	fake.failure = command.ErrNotConnected

	_, err := command.NewServer(fake).Reset(t.Context(), &pb.ResetRequest{
		StationId: station,
		Type:      pb.ResetType_RESET_TYPE_HARD,
	})
	if status.Code(err) != codes.Unavailable {
		t.Errorf("err = %v, want Unavailable", err)
	}
}

// A Caller that refuses a value in the Call gives InvalidArgument.
func TestServer_invalidCall(t *testing.T) {
	t.Parallel()

	fake := newStation(accepted)
	fake.failure = fmt.Errorf("credentials: %w", command.ErrInvalidCall)

	_, err := command.NewServer(fake).ChangeConfiguration(
		t.Context(), &pb.ChangeConfigurationRequest{
			StationId: station, Key: "SecurityProfile", Value: "9",
		},
	)
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("err = %v, want InvalidArgument", err)
	}
}

// A Charge Point that sends no answer within the session's timeout gives
// DeadlineExceeded (OCPP-J 1.6, section 4.1.1).
func TestServer_noAnswer(t *testing.T) {
	t.Parallel()

	fake := newStation(accepted)
	fake.failure = fmt.Errorf("session: %w", command.ErrNoAnswer)

	_, err := command.NewServer(fake).Reset(t.Context(), &pb.ResetRequest{
		StationId: station,
		Type:      pb.ResetType_RESET_TYPE_SOFT,
	})
	if status.Code(err) != codes.DeadlineExceeded {
		t.Errorf("err = %v, want DeadlineExceeded", err)
	}
}

// A CALLERROR of the Charge Point (OCPP-J 1.6, section 4.2.3) becomes
// Aborted with a CallError detail.
func TestServer_callError(t *testing.T) {
	t.Parallel()

	fake := newStation(accepted)
	fake.errored = true

	_, err := command.NewServer(fake).ClearCache(
		t.Context(), &pb.ClearCacheRequest{StationId: station},
	)
	if status.Code(err) != codes.Aborted {
		t.Fatalf("err = %v, want Aborted", err)
	}

	details := status.Convert(err).Details()
	if len(details) != onlyOne {
		t.Fatalf("details = %v, want one CallError", details)
	}

	detail, ok := details[first].(*pb.CallError)
	if !ok || detail.GetErrorCode() != "NotImplemented" ||
		detail.GetErrorDescription() != "no" ||
		detail.GetErrorDetails() != "{}" {
		t.Errorf("detail = %v", details[first])
	}
}

// A request that breaks the spec is refused before anything is sent: an
// idTag is a CiString20 (OCPP 1.6, section 7.28), and RemoteStart's
// connectorId must be above 0 (section 6.33).
func TestServer_invalidRequest(t *testing.T) {
	t.Parallel()

	tests := map[string]*pb.RemoteStartTransactionRequest{
		"long idTag": {
			StationId:       station,
			ConnectorId:     nil,
			IdTag:           strings.Repeat("A", tooLong),
			ChargingProfile: nil,
		},
		"connector 0": {
			StationId:       station,
			ConnectorId:     new(int32(mainController)),
			IdTag:           idTag,
			ChargingProfile: nil,
		},
		"no station": {
			StationId:       "",
			ConnectorId:     nil,
			IdTag:           idTag,
			ChargingProfile: nil,
		},
	}

	for name, request := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checkRefused(t, request)
		})
	}
}

// checkRefused checks that a RemoteStartTransaction request is refused
// with InvalidArgument and that nothing is sent.
func checkRefused(t *testing.T, request *pb.RemoteStartTransactionRequest) {
	t.Helper()

	fake := newStation(accepted)

	_, err := command.NewServer(fake).RemoteStartTransaction(
		t.Context(), request,
	)
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("err = %v, want InvalidArgument", err)
	}

	if len(fake.calls) != none {
		t.Error("a call was sent")
	}
}

// A .conf that breaks the spec is an Internal error, not an answer.
func TestServer_invalidConf(t *testing.T) {
	t.Parallel()

	fake := newStation(`{"status":"Maybe"}`)

	_, err := command.NewServer(fake).Reset(t.Context(), &pb.ResetRequest{
		StationId: station,
		Type:      pb.ResetType_RESET_TYPE_SOFT,
	})
	if status.Code(err) != codes.Internal {
		t.Errorf("err = %v, want Internal", err)
	}
}

// The caller's deadline ends the wait for the Charge Point's answer.
func TestServer_deadline(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	fake := newStation(accepted)

	_, err := command.NewServer(fake).ClearCache(
		ctx, &pb.ClearCacheRequest{StationId: station},
	)
	if status.Code(err) != codes.Canceled {
		t.Errorf("err = %v, want Canceled", err)
	}
}

// Any other failure of the Caller is Internal.
func TestServer_callerFailure(t *testing.T) {
	t.Parallel()

	fake := newStation(accepted)
	fake.failure = errQueueDown

	_, err := command.NewServer(fake).ClearCache(
		t.Context(), &pb.ClearCacheRequest{StationId: station},
	)
	if status.Code(err) != codes.Internal {
		t.Errorf("err = %v, want Internal", err)
	}
}

// A ChargingProfile travels with its decimals as text (OCPP 1.6, sections
// 7.8, 7.13 and 7.14; the limit keeps its one fraction digit).
func TestServer_remoteStartChargingProfile(t *testing.T) {
	t.Parallel()

	fake := newStation(accepted)

	_, err := command.NewServer(fake).RemoteStartTransaction(
		t.Context(),
		&pb.RemoteStartTransactionRequest{
			StationId:       station,
			ConnectorId:     connectorID(),
			IdTag:           idTag,
			ChargingProfile: chargingProfile(txProfile, nil),
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	payload := fake.sent(t).payload
	if !strings.Contains(payload, `"limit":16.5`) ||
		!strings.Contains(payload, `"chargingProfilePurpose":"TxProfile"`) {
		t.Errorf("payload = %s", payload)
	}
}
