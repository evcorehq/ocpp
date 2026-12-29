package command

import (
	"errors"

	pb "github.com/evcorehq/ocppapi/command"
	"github.com/evcorehq/ocppapi/ocpp21/types"
	"github.com/evcorehq/ocppapi/translate"
	"google.golang.org/protobuf/proto"
)

// The purposes of a profile that rules name.
//
//nolint:lll,revive // The names are longer than a line.
const (
	noPurpose = types.ChargingProfilePurposeEnumType_CHARGING_PROFILE_PURPOSE_ENUM_TYPE_UNSPECIFIED
	external  = types.ChargingProfilePurposeEnumType_CHARGING_PROFILE_PURPOSE_ENUM_TYPE_CHARGING_STATION_EXTERNAL_CONSTRAINTS
	local     = types.ChargingProfilePurposeEnumType_CHARGING_PROFILE_PURPOSE_ENUM_TYPE_LOCAL_GENERATION
)

var (
	errClearNothing = errors.New("must have either chargingProfileId, or " +
		"chargingProfileCriteria with evseId, chargingProfilePurpose or " +
		"stackLevel (K10.FR.02)")
	errClearPurpose = errors.New("chargingProfileCriteria." +
		"chargingProfilePurpose: must not be " +
		"ChargingStationExternalConstraints or LocalGeneration (K10.FR.06)")
)

// checkUseCase checks the rules on a command that are in a use case of OCPP
// 2.0.1 and 2.1 (Part 2) and not in the message itself. The message library
// does not know them.
func checkUseCase(version translate.Version, request proto.Message) error {
	clearing, isClear := request.(*pb.ClearChargingProfileRequest)
	if !isClear || version == translate.OCPP16 {
		return nil
	}

	return checkClear(version, clearing)
}

// checkClear checks the rules on a ClearChargingProfileRequest.
func checkClear(
	version translate.Version, request *pb.ClearChargingProfileRequest,
) error {
	criteria := request.GetChargingProfileCriteria()
	hasID := request.ChargingProfileId != nil

	if hasID == (criteria != nil) || (!hasID && isEmpty(criteria)) {
		return errClearNothing
	}

	// OCPP 2.0.1 does not have K10.FR.06.
	purpose := criteria.GetChargingProfilePurpose()
	if version == translate.OCPP21 &&
		(purpose == external || purpose == local) {
		return errClearPurpose
	}

	return nil
}

// isEmpty reports whether the criteria name no profile.
func isEmpty(criteria *types.ClearChargingProfileType) bool {
	return criteria.EvseId == nil && criteria.StackLevel == nil &&
		criteria.GetChargingProfilePurpose() == noPurpose
}
