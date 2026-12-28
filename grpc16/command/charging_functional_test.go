//go:build !unit && !integration

package command_test

import (
	"context"
	"testing"

	"github.com/evcorehq/ocpp/grpc16/command"
	pb "github.com/evcorehq/ocppapi/ocpp16/command"
	pbtypes "github.com/evcorehq/ocppapi/ocpp16/types"
	"google.golang.org/protobuf/proto"
)

const (
	// scheduleDuration is the length of a charging schedule, in seconds.
	scheduleDuration = 3600
	// beyond is a number that is no value of any enumeration.
	beyond = 99
	// setChargingProfile is the Action of section 5.16.
	setChargingProfile = "SetChargingProfile"
)

// The enum values of the smart charging tests.
const (
	profileOK     = pb.ChargingProfileStatus_CHARGING_PROFILE_STATUS_ACCEPTED
	profileNotSup = pb.
			ChargingProfileStatus_CHARGING_PROFILE_STATUS_NOT_SUPPORTED
	profileUnknown = pb.
			ClearChargingProfileStatus_CLEAR_CHARGING_PROFILE_STATUS_UNKNOWN
	scheduleOK = pb.
			GetCompositeScheduleStatus_GET_COMPOSITE_SCHEDULE_STATUS_ACCEPTED
	noSchedule = pb.
			GetCompositeScheduleStatus_GET_COMPOSITE_SCHEDULE_STATUS_REJECTED
	noPurpose = pbtypes.
			ChargingProfilePurposeType_CHARGING_PROFILE_PURPOSE_TYPE_UNSPECIFIED
	// The generated names of these two are longer than a line.
	maxProfile       pbtypes.ChargingProfilePurposeType = 1
	txDefaultProfile pbtypes.ChargingProfilePurposeType = 2
	noUnit                                              = pbtypes.
				ChargingRateUnitType_CHARGING_RATE_UNIT_TYPE_UNSPECIFIED
)

// chargingProfile returns a Relative profile of one period, 16.5 A.
func chargingProfile(
	purpose pbtypes.ChargingProfilePurposeType,
	transactionID *int32,
) *pbtypes.ChargingProfile {
	return &pbtypes.ChargingProfile{
		ChargingProfileId:      connector,
		TransactionId:          transactionID,
		StackLevel:             mainController,
		ChargingProfilePurpose: purpose,
		ChargingProfileKind:    relative,
		RecurrencyKind:         noKind,
		ValidFrom:              nil,
		ValidTo:                nil,
		ChargingSchedule: &pbtypes.ChargingSchedule{
			Duration:         nil,
			StartSchedule:    nil,
			ChargingRateUnit: amperes,
			ChargingSchedulePeriod: []*pbtypes.ChargingSchedulePeriod{{
				StartPeriod:  mainController,
				Limit:        "16.5",
				NumberPhases: nil,
			}},
			MinChargingRate: nil,
		},
	}
}

// setProfile returns the operation that sends a profile to a connector.
func setProfile(
	ctx context.Context,
	connectorID int32,
	profile *pbtypes.ChargingProfile,
) func(*command.Server) (proto.Message, error) {
	return func(server *command.Server) (proto.Message, error) {
		return server.SetChargingProfile(ctx, &pb.SetChargingProfileRequest{
			StationId:          station,
			ConnectorId:        connectorID,
			CsChargingProfiles: profile,
		})
	}
}

// profileOperations lists SetChargingProfile with each purpose (section
// 3.13.1).
func profileOperations(ctx context.Context) map[string]operation {
	const schedule = `"chargingProfileKind":"Relative","chargingSchedule":` +
		`{"chargingRateUnit":"A","chargingSchedulePeriod":` +
		`[{"startPeriod":0,"limit":16.5}]}}}`

	return map[string]operation{
		"SetChargingProfile ChargePointMaxProfile": {
			call: setProfile(
				ctx, mainController, chargingProfile(maxProfile, nil),
			),
			action: setChargingProfile,
			payload: `{"connectorId":0,"csChargingProfiles":` +
				`{"chargingProfileId":1,"stackLevel":0,` +
				`"chargingProfilePurpose":"ChargePointMaxProfile",` + schedule,
			reply: accepted,
			want:  &pb.SetChargingProfileResponse{Status: profileOK},
		},
		"SetChargingProfile TxDefaultProfile": {
			call: setProfile(
				ctx, connector, chargingProfile(txDefaultProfile, nil),
			),
			action: setChargingProfile,
			payload: `{"connectorId":1,"csChargingProfiles":` +
				`{"chargingProfileId":1,"stackLevel":0,` +
				`"chargingProfilePurpose":"TxDefaultProfile",` + schedule,
			reply: `{"status":"NotSupported"}`,
			want:  &pb.SetChargingProfileResponse{Status: profileNotSup},
		},
		"SetChargingProfile TxProfile": {
			call: setProfile(ctx, connector,
				chargingProfile(txProfile, new(int32(transaction)))),
			action: setChargingProfile,
			payload: `{"connectorId":1,"csChargingProfiles":` +
				`{"chargingProfileId":1,"transactionId":42,"stackLevel":0,` +
				`"chargingProfilePurpose":"TxProfile",` + schedule,
			reply: accepted,
			want:  &pb.SetChargingProfileResponse{Status: profileOK},
		},
	}
}

// clearOperations lists ClearChargingProfile by id, by criteria and for every
// profile (section 6.13; errata v4.0, item 3.26).
func clearOperations(ctx context.Context) map[string]operation {
	requests := map[string]*pb.ClearChargingProfileRequest{
		`{"id":1}`: {
			StationId: station, Id: new(int32(connector)), ConnectorId: nil,
			ChargingProfilePurpose: noPurpose, StackLevel: nil,
		},
		`{"connectorId":1,"chargingProfilePurpose":"TxDefaultProfile",` +
			`"stackLevel":0}`: {
			StationId: station, Id: nil, ConnectorId: connectorID(),
			ChargingProfilePurpose: txDefaultProfile,
			StackLevel:             new(int32(mainController)),
		},
		`{}`: {
			StationId: station, Id: nil, ConnectorId: nil,
			ChargingProfilePurpose: noPurpose, StackLevel: nil,
		},
	}
	all := make(map[string]operation, len(requests))

	for payload, request := range requests {
		all["ClearChargingProfile "+payload] = operation{
			call: func(server *command.Server) (proto.Message, error) {
				return server.ClearChargingProfile(ctx, request)
			},
			action:  "ClearChargingProfile",
			payload: payload,
			reply:   `{"status":"Unknown"}`,
			want:    &pb.ClearChargingProfileResponse{Status: profileUnknown},
		}
	}

	return all
}

// compositeOperations lists GetCompositeSchedule with and without a schedule
// in the answer (section 6.22).
func compositeOperations(ctx context.Context) map[string]operation {
	return map[string]operation{
		"GetCompositeSchedule Accepted": {
			call: func(server *command.Server) (proto.Message, error) {
				return server.GetCompositeSchedule(
					ctx, compositeSchedule(amperes),
				)
			},
			action: "GetCompositeSchedule",
			payload: `{"connectorId":1,"duration":3600,` +
				`"chargingRateUnit":"A"}`,
			reply: `{"status":"Accepted","connectorId":1,` +
				`"scheduleStart":"2026-12-21T13:00:00Z","chargingSchedule":` +
				`{"duration":3600,"startSchedule":"2026-12-21T13:00:00Z",` +
				`"chargingRateUnit":"A","chargingSchedulePeriod":` +
				`[{"startPeriod":0,"limit":16.5,"numberPhases":1}],` +
				`"minChargingRate":6.1}}`,
			want: &pb.GetCompositeScheduleResponse{
				Status:        scheduleOK,
				ConnectorId:   connectorID(),
				ScheduleStart: afternoon(),
				ChargingSchedule: &pbtypes.ChargingSchedule{
					Duration:         new(int32(scheduleDuration)),
					StartSchedule:    afternoon(),
					ChargingRateUnit: amperes,
					ChargingSchedulePeriod: []*pbtypes.ChargingSchedulePeriod{{
						StartPeriod:  mainController,
						Limit:        "16.5",
						NumberPhases: connectorID(),
					}},
					MinChargingRate: new("6.1"),
				},
			},
		},
		"GetCompositeSchedule Rejected": {
			call: func(server *command.Server) (proto.Message, error) {
				return server.GetCompositeSchedule(
					ctx, compositeSchedule(noUnit),
				)
			},
			action:  "GetCompositeSchedule",
			payload: `{"connectorId":1,"duration":3600}`,
			reply:   rejected,
			want: &pb.GetCompositeScheduleResponse{
				Status:           noSchedule,
				ConnectorId:      nil,
				ScheduleStart:    nil,
				ChargingSchedule: nil,
			},
		},
	}
}

// compositeSchedule returns a GetCompositeSchedule request for one hour.
func compositeSchedule(
	unit pbtypes.ChargingRateUnitType,
) *pb.GetCompositeScheduleRequest {
	return &pb.GetCompositeScheduleRequest{
		StationId:        station,
		ConnectorId:      connector,
		Duration:         scheduleDuration,
		ChargingRateUnit: unit,
	}
}

// A smart charging request that breaks a rule of the Central System, or
// misses a required field, is refused before anything is sent (sections
// 3.13.1 and 5.16).
func TestServer_chargingRefusals(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	inTransaction := new(int32(transaction))
	tests := map[string]func(*command.Server) (proto.Message, error){
		"ChargePointMaxProfile on a connector": setProfile(
			ctx, connector, chargingProfile(maxProfile, nil),
		),
		"TxProfile on connector 0": setProfile(
			ctx, mainController, chargingProfile(txProfile, inTransaction),
		),
		"TxProfile without transactionId": setProfile(
			ctx, connector, chargingProfile(txProfile, nil),
		),
		"TxDefaultProfile with transactionId": setProfile(
			ctx, connector, chargingProfile(txDefaultProfile, inTransaction),
		),
		"no csChargingProfiles": setProfile(ctx, connector, nil),
		"unknown purpose": func(
			server *command.Server,
		) (proto.Message, error) {
			return server.ClearChargingProfile(
				ctx, &pb.ClearChargingProfileRequest{
					StationId: station, Id: nil, ConnectorId: nil,
					ChargingProfilePurpose: beyond, StackLevel: nil,
				},
			)
		},
		"unknown unit": func(server *command.Server) (proto.Message, error) {
			return server.GetCompositeSchedule(ctx, compositeSchedule(beyond))
		},
		"RemoteStartTransaction with transactionId": func(
			server *command.Server,
		) (proto.Message, error) {
			request := &pb.RemoteStartTransactionRequest{
				StationId: station, ConnectorId: connectorID(), IdTag: idTag,
				ChargingProfile: chargingProfile(txProfile, inTransaction),
			}

			return server.RemoteStartTransaction(ctx, request)
		},
	}

	for name, call := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checkRefusal(t, call)
		})
	}
}
