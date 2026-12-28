//go:build !unit && !integration

package command_test

import (
	"context"
	"testing"

	"github.com/evcorehq/ocpp/grpc16/command"
	pb "github.com/evcorehq/ocppapi/ocpp16/command"
	pbtypes "github.com/evcorehq/ocppapi/ocpp16/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	// reservation is the reservationId of the tests.
	reservation = 7
	// listVersion is the version of the Local Authorization List.
	listVersion = 3
	// notSupportedVersion is the listVersion of a Charge Point without
	// Local Authorization Lists (section 5.10).
	notSupportedVersion = -1
	// emptyVersion is a listVersion that SendLocalList must not use (errata
	// v4.0, item 3.52).
	emptyVersion = 0
	// retries and retryInterval are those of an upload or a download.
	retries       = 2
	retryInterval = 60
	// afternoonSeconds is 2026-12-21T13:00:00Z in Unix time.
	afternoonSeconds = 1797858000
	// sendLocalList is the Action of section 5.15.
	sendLocalList = "SendLocalList"
	// parentTag is the parentIdTag of a reservation.
	parentTag = "PARENT"
	// location is where a file goes to or comes from.
	location = "https://example.com/files"
)

// The enum values of the tests.
const (
	cancelled   = pb.CancelReservationStatus_CANCEL_RESERVATION_STATUS_ACCEPTED
	occupied    = pb.ReservationStatus_RESERVATION_STATUS_OCCUPIED
	full        = pb.UpdateType_UPDATE_TYPE_FULL
	noUpdate    = pb.UpdateType_UPDATE_TYPE_UNSPECIFIED
	listFailed  = pb.UpdateStatus_UPDATE_STATUS_FAILED
	meterValues = pb.MessageTrigger_MESSAGE_TRIGGER_METER_VALUES
	noTrigger   = pb.MessageTrigger_MESSAGE_TRIGGER_UNSPECIFIED
	noTriggered = pb.TriggerMessageStatus_TRIGGER_MESSAGE_STATUS_NOT_IMPLEMENTED
	tagAccepted = pbtypes.AuthorizationStatus_AUTHORIZATION_STATUS_ACCEPTED
)

// afternoon returns 2026-12-21T13:00:00Z.
func afternoon() *timestamppb.Timestamp {
	return &timestamppb.Timestamp{Seconds: afternoonSeconds, Nanos: none}
}

// reservationOperations lists CancelReservation and ReserveNow.
func reservationOperations(ctx context.Context) map[string]operation {
	return map[string]operation{
		"CancelReservation": {
			call: func(server *command.Server) (proto.Message, error) {
				request := &pb.CancelReservationRequest{
					StationId: station, ReservationId: reservation,
				}

				return server.CancelReservation(ctx, request)
			},
			action:  "CancelReservation",
			payload: `{"reservationId":7}`,
			reply:   accepted,
			want:    &pb.CancelReservationResponse{Status: cancelled},
		},
		"ReserveNow": {
			call: func(server *command.Server) (proto.Message, error) {
				return server.ReserveNow(ctx, &pb.ReserveNowRequest{
					StationId:     station,
					ConnectorId:   connector,
					ExpiryDate:    afternoon(),
					IdTag:         idTag,
					ParentIdTag:   new(parentTag),
					ReservationId: reservation,
				})
			},
			action: "ReserveNow",
			payload: `{"connectorId":1,"expiryDate":"2026-12-21T13:00:00Z",` +
				`"idTag":"04A2B3C4","parentIdTag":"PARENT",` +
				`"reservationId":7}`,
			reply: `{"status":"Occupied"}`,
			want:  &pb.ReserveNowResponse{Status: occupied},
		},
	}
}

// localListOperations lists GetLocalListVersion and SendLocalList.
func localListOperations(ctx context.Context) map[string]operation {
	return map[string]operation{
		"GetLocalListVersion": {
			call: func(server *command.Server) (proto.Message, error) {
				request := &pb.GetLocalListVersionRequest{StationId: station}

				return server.GetLocalListVersion(ctx, request)
			},
			action:  "GetLocalListVersion",
			payload: `{}`,
			reply:   `{"listVersion":-1}`,
			want: &pb.GetLocalListVersionResponse{
				ListVersion: notSupportedVersion,
			},
		},
		"SendLocalList": {
			call: func(server *command.Server) (proto.Message, error) {
				return server.SendLocalList(ctx, localList(listVersion, full))
			},
			action: sendLocalList,
			payload: `{"listVersion":3,"localAuthorizationList":[{"idTag":` +
				`"04A2B3C4","idTagInfo":{"status":"Accepted"}}],` +
				`"updateType":"Full"}`,
			reply: failedReply,
			want:  &pb.SendLocalListResponse{Status: listFailed},
		},
		"SendLocalList that deletes": {
			call: func(server *command.Server) (proto.Message, error) {
				request := localList(
					listVersion, pb.UpdateType_UPDATE_TYPE_DIFFERENTIAL,
				)
				request.LocalAuthorizationList[first].IdTagInfo = nil

				return server.SendLocalList(ctx, request)
			},
			action: sendLocalList,
			payload: `{"listVersion":3,"localAuthorizationList":` +
				`[{"idTag":"04A2B3C4"}],"updateType":"Differential"}`,
			reply: failedReply,
			want:  &pb.SendLocalListResponse{Status: listFailed},
		},
	}
}

// localList returns a SendLocalList request with one accepted idTag.
func localList(
	version int32,
	update pb.UpdateType,
) *pb.SendLocalListRequest {
	return &pb.SendLocalListRequest{
		StationId:   station,
		ListVersion: version,
		LocalAuthorizationList: []*pb.AuthorizationData{{
			IdTag: idTag,
			IdTagInfo: &pbtypes.IdTagInfo{
				Status: tagAccepted, ExpiryDate: nil, ParentIdTag: nil,
			},
		}},
		UpdateType: update,
	}
}

// maintenanceOperations lists GetDiagnostics, TriggerMessage and
// UpdateFirmware.
func maintenanceOperations(ctx context.Context) map[string]operation {
	return map[string]operation{
		"GetDiagnostics": {
			call: func(server *command.Server) (proto.Message, error) {
				return server.GetDiagnostics(ctx, &pb.GetDiagnosticsRequest{
					StationId:     station,
					Location:      location,
					Retries:       new(int32(retries)),
					RetryInterval: new(int32(retryInterval)),
					StartTime:     afternoon(),
					StopTime:      afternoon(),
				})
			},
			action: "GetDiagnostics",
			payload: `{"location":"https://example.com/files","retries":2,` +
				`"retryInterval":60,"startTime":"2026-12-21T13:00:00Z",` +
				`"stopTime":"2026-12-21T13:00:00Z"}`,
			reply: `{"fileName":"cp.log"}`,
			want:  &pb.GetDiagnosticsResponse{FileName: new("cp.log")},
		},
		"TriggerMessage": {
			call: func(server *command.Server) (proto.Message, error) {
				return server.TriggerMessage(ctx, &pb.TriggerMessageRequest{
					StationId:        station,
					RequestedMessage: meterValues,
					ConnectorId:      connectorID(),
				})
			},
			action:  "TriggerMessage",
			payload: `{"requestedMessage":"MeterValues","connectorId":1}`,
			reply:   `{"status":"NotImplemented"}`,
			want:    &pb.TriggerMessageResponse{Status: noTriggered},
		},
		"UpdateFirmware": {
			call: func(server *command.Server) (proto.Message, error) {
				return server.UpdateFirmware(ctx, &pb.UpdateFirmwareRequest{
					StationId:     station,
					Location:      location,
					Retries:       new(int32(retries)),
					RetrieveDate:  afternoon(),
					RetryInterval: new(int32(retryInterval)),
				})
			},
			action: "UpdateFirmware",
			payload: `{"location":"https://example.com/files","retries":2,` +
				`"retrieveDate":"2026-12-21T13:00:00Z","retryInterval":60}`,
			reply: `{}`,
			want:  &pb.UpdateFirmwareResponse{},
		},
	}
}

// refusals lists requests that break a rule of chapter 6, or miss a
// required field.
func refusals(
	ctx context.Context,
) map[string]func(*command.Server) (proto.Message, error) {
	return map[string]func(*command.Server) (proto.Message, error){
		"ReserveNow without expiryDate": func(
			server *command.Server,
		) (proto.Message, error) {
			return server.ReserveNow(ctx, &pb.ReserveNowRequest{
				StationId: station, ConnectorId: connector, ExpiryDate: nil,
				IdTag: idTag, ParentIdTag: nil, ReservationId: reservation,
			})
		},
		"SendLocalList with version 0": func(
			server *command.Server,
		) (proto.Message, error) {
			return server.SendLocalList(ctx, localList(emptyVersion, full))
		},
		"SendLocalList without updateType": func(
			server *command.Server,
		) (proto.Message, error) {
			return server.SendLocalList(
				ctx, localList(listVersion, noUpdate),
			)
		},
		"SendLocalList Full without idTagInfo": func(
			server *command.Server,
		) (proto.Message, error) {
			request := localList(listVersion, full)
			request.LocalAuthorizationList[first].IdTagInfo = nil

			return server.SendLocalList(ctx, request)
		},
		"TriggerMessage without requestedMessage": func(
			server *command.Server,
		) (proto.Message, error) {
			return server.TriggerMessage(ctx, &pb.TriggerMessageRequest{
				StationId: station, RequestedMessage: noTrigger,
				ConnectorId: nil,
			})
		},
		"UpdateFirmware without retrieveDate": func(
			server *command.Server,
		) (proto.Message, error) {
			return server.UpdateFirmware(ctx, &pb.UpdateFirmwareRequest{
				StationId: station, Location: location, Retries: nil,
				RetrieveDate: nil, RetryInterval: nil,
			})
		},
	}
}

// A request of the other feature profiles that breaks the spec is refused
// before anything is sent.
func TestServer_refusals(t *testing.T) {
	t.Parallel()

	for name, call := range refusals(t.Context()) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checkRefusal(t, call)
		})
	}
}

// checkRefusal checks that call gets InvalidArgument and that nothing is
// sent.
func checkRefusal(
	t *testing.T,
	call func(*command.Server) (proto.Message, error),
) {
	t.Helper()

	fake := newStation(accepted)

	_, err := call(command.NewServer(fake))
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("err = %v, want InvalidArgument", err)
	}

	if len(fake.calls) != none {
		t.Error("a call was sent")
	}
}
