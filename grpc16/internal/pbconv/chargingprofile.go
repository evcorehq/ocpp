package pbconv

import (
	"fmt"

	types "github.com/evcorehq/ocpp16types"
	pb "github.com/evcorehq/ocppapi/ocpp16/types"
)

// ChargingProfile returns the ChargingProfile of an optional proto
// ChargingProfile (section 7.8), checked by ocpp16types, or nil when it is
// not sent.
func ChargingProfile(
	field string,
	value *pb.ChargingProfile,
) (*types.ChargingProfile, error) {
	if value == nil {
		return nil, nil //nolint:nilnil // nil means not sent.
	}

	fields, err := chargingProfileFields(field, value)
	if err != nil {
		return nil, err
	}

	profile, err := types.NewChargingProfile(fields)
	if err != nil {
		return nil, fmt.Errorf(fieldError, field, err)
	}

	return &profile, nil
}

// chargingProfileFields converts and checks each field of a proto
// ChargingProfile.
func chargingProfileFields(
	field string,
	value *pb.ChargingProfile,
) (types.ChargingProfileFields, error) {
	var fields types.ChargingProfileFields

	purpose, err := SpecValue(field+".chargingProfilePurpose",
		value.GetChargingProfilePurpose(), chargingProfilePurposes())
	if err != nil {
		return fields, err
	}

	kind, err := SpecValue(field+".chargingProfileKind",
		value.GetChargingProfileKind(), chargingProfileKinds())
	if err != nil {
		return fields, err
	}

	recurrency, err := OptionalSpecValue(field+".recurrencyKind",
		value.GetRecurrencyKind(), recurrencyKinds())
	if err != nil {
		return fields, err
	}

	validFrom, err := OptionalDateTime(field+".validFrom", value.GetValidFrom())
	if err != nil {
		return fields, err
	}

	validTo, err := OptionalDateTime(field+".validTo", value.GetValidTo())
	if err != nil {
		return fields, err
	}

	schedule, err := chargingSchedule(
		field+".chargingSchedule", value.GetChargingSchedule(),
	)
	if err != nil {
		return fields, err
	}

	fields, err = chargingProfileIntegers(field, value)
	if err != nil {
		return fields, err
	}

	return types.ChargingProfileFields{
		ChargingProfileId:      fields.ChargingProfileId,
		TransactionId:          fields.TransactionId,
		StackLevel:             fields.StackLevel,
		ChargingProfilePurpose: purpose,
		ChargingProfileKind:    kind,
		RecurrencyKind:         recurrency,
		ValidFrom:              validFrom,
		ValidTo:                validTo,
		ChargingSchedule:       schedule,
	}, nil
}

// chargingProfileIntegers converts the integer fields of a proto
// ChargingProfile: chargingProfileId, transactionId and stackLevel.
func chargingProfileIntegers(
	field string,
	value *pb.ChargingProfile,
) (types.ChargingProfileFields, error) {
	var fields types.ChargingProfileFields

	profileID, err := Integer(
		field+".chargingProfileId", value.GetChargingProfileId(),
	)
	if err != nil {
		return fields, err
	}

	transactionID, err := OptionalInteger(
		field+".transactionId", value.TransactionId,
	)
	if err != nil {
		return fields, err
	}

	stackLevel, err := Integer(field+".stackLevel", value.GetStackLevel())
	if err != nil {
		return fields, err
	}

	fields.ChargingProfileId = profileID
	fields.TransactionId = transactionID
	fields.StackLevel = stackLevel

	return fields, nil
}

// chargingSchedule returns the ChargingSchedule of a proto
// ChargingSchedule (section 7.13), checked by ocpp16types.
func chargingSchedule(
	field string,
	value *pb.ChargingSchedule,
) (types.ChargingSchedule, error) {
	if value == nil {
		return types.ChargingSchedule{}, fmt.Errorf(
			fieldError, field, ErrUnspecified,
		)
	}

	unit, err := SpecValue(field+".chargingRateUnit",
		value.GetChargingRateUnit(), chargingRateUnits())
	if err != nil {
		return types.ChargingSchedule{}, err
	}

	duration, err := OptionalInteger(field+".duration", value.Duration)
	if err != nil {
		return types.ChargingSchedule{}, err
	}

	start, err := OptionalDateTime(
		field+".startSchedule", value.GetStartSchedule(),
	)
	if err != nil {
		return types.ChargingSchedule{}, err
	}

	minRate, err := optionalDecimal(
		field+".minChargingRate", value.MinChargingRate,
	)
	if err != nil {
		return types.ChargingSchedule{}, err
	}

	periods, err := chargingSchedulePeriods(
		field+".chargingSchedulePeriod", value.GetChargingSchedulePeriod(),
	)
	if err != nil {
		return types.ChargingSchedule{}, err
	}

	schedule, err := types.NewChargingSchedule(types.ChargingScheduleFields{
		Duration:               duration,
		StartSchedule:          start,
		ChargingRateUnit:       unit,
		ChargingSchedulePeriod: periods,
		MinChargingRate:        minRate,
	})
	if err != nil {
		return types.ChargingSchedule{}, fmt.Errorf(fieldError, field, err)
	}

	return schedule, nil
}

// chargingSchedulePeriods returns the periods of a proto ChargingSchedule
// (section 7.14), each checked by ocpp16types.
func chargingSchedulePeriods(
	field string,
	values []*pb.ChargingSchedulePeriod,
) ([]types.ChargingSchedulePeriod, error) {
	periods := make([]types.ChargingSchedulePeriod, len(values))

	for index, value := range values {
		period, err := chargingSchedulePeriod(
			fmt.Sprintf("%s[%d]", field, index), value,
		)
		if err != nil {
			return nil, err
		}

		periods[index] = period
	}

	return periods, nil
}

// chargingSchedulePeriod returns one period of a proto ChargingSchedule
// (section 7.14), checked by ocpp16types.
func chargingSchedulePeriod(
	field string,
	value *pb.ChargingSchedulePeriod,
) (types.ChargingSchedulePeriod, error) {
	start, err := Integer(field+".startPeriod", value.GetStartPeriod())
	if err != nil {
		return types.ChargingSchedulePeriod{}, err
	}

	limit, err := types.NewDecimal(value.GetLimit())
	if err != nil {
		return types.ChargingSchedulePeriod{}, fmt.Errorf(
			"%s.limit: %w", field, err,
		)
	}

	phases, err := OptionalInteger(field+".numberPhases", value.NumberPhases)
	if err != nil {
		return types.ChargingSchedulePeriod{}, err
	}

	period, err := types.NewChargingSchedulePeriod(
		types.ChargingSchedulePeriodFields{
			StartPeriod:  start,
			Limit:        limit,
			NumberPhases: phases,
		},
	)
	if err != nil {
		return types.ChargingSchedulePeriod{}, fmt.Errorf(
			fieldError, field, err,
		)
	}

	return period, nil
}

// OptionalInteger returns nil for an unset proto int32, and the checked
// Integer otherwise.
func OptionalInteger(field string, value *int32) (*types.Integer, error) {
	if value == nil {
		return nil, nil //nolint:nilnil // nil means not sent.
	}

	integer, err := Integer(field, *value)
	if err != nil {
		return nil, err
	}

	return &integer, nil
}

// optionalDecimal returns nil for an unset decimal text, and the checked
// Decimal otherwise.
func optionalDecimal(field string, value *string) (*types.Decimal, error) {
	if value == nil {
		return nil, nil //nolint:nilnil // nil means not sent.
	}

	decimal, err := types.NewDecimal(*value)
	if err != nil {
		return nil, fmt.Errorf(fieldError, field, err)
	}

	return &decimal, nil
}

// ChargingProfilePurpose returns the ChargingProfilePurposeType of an
// optional proto value (section 7.10), or nil when it is UNSPECIFIED.
func ChargingProfilePurpose(
	field string,
	value pb.ChargingProfilePurposeType,
) (*types.ChargingProfilePurposeType, error) {
	return OptionalSpecValue(field, value, chargingProfilePurposes())
}

// ChargingRateUnit returns the ChargingRateUnitType of an optional proto
// value (section 7.12), or nil when it is UNSPECIFIED.
func ChargingRateUnit(
	field string,
	value pb.ChargingRateUnitType,
) (*types.ChargingRateUnitType, error) {
	return OptionalSpecValue(field, value, chargingRateUnits())
}

// ChargingScheduleProto returns the proto form of an optional
// ChargingSchedule (section 7.13), or nil.
func ChargingScheduleProto(value *types.ChargingSchedule) *pb.ChargingSchedule {
	if value == nil {
		return nil
	}

	var minRate *string

	if rate := value.MinChargingRate(); rate != nil {
		text := rate.String()
		minRate = &text
	}

	periods := value.ChargingSchedulePeriod()
	out := make([]*pb.ChargingSchedulePeriod, len(periods))

	for index, period := range periods {
		out[index] = &pb.ChargingSchedulePeriod{
			StartPeriod:  period.StartPeriod().Value(),
			Limit:        period.Limit().String(),
			NumberPhases: OptionalInt32(period.NumberPhases()),
		}
	}

	return &pb.ChargingSchedule{
		Duration:      OptionalInt32(value.Duration()),
		StartSchedule: OptionalTimestamp(value.StartSchedule()),
		ChargingRateUnit: ProtoValue[pb.ChargingRateUnitType](
			value.ChargingRateUnit(), chargingRateUnits(),
		),
		ChargingSchedulePeriod: out,
		MinChargingRate:        minRate,
	}
}
