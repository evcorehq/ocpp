package pbconv

import (
	"fmt"
	"time"

	types "github.com/evcorehq/ocpp16types"
	pb "github.com/evcorehq/ocppapi/ocpp16/types"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// fieldError is the format of an error about one field.
const fieldError = "%s: %w"

// Timestamp returns the proto form of a dateTime.
func Timestamp(value types.DateTime) *timestamppb.Timestamp {
	return timestamppb.New(value.Value())
}

// DateTime returns the dateTime of a proto timestamp, checked by
// ocpp16types.NewDateTime.
func DateTime(field string, value *timestamppb.Timestamp) (
	types.DateTime,
	error,
) {
	if value == nil {
		return types.DateTime{}, fmt.Errorf(fieldError, field, ErrUnspecified)
	}

	err := value.CheckValid()
	if err != nil {
		return types.DateTime{}, fmt.Errorf(fieldError, field, err)
	}

	text := value.AsTime().UTC().Format(time.RFC3339Nano)

	dateTime, err := types.NewDateTime(text)
	if err != nil {
		return types.DateTime{}, fmt.Errorf(fieldError, field, err)
	}

	return dateTime, nil
}

// Integer returns the integer of a proto int32, checked by
// ocpp16types.NewInteger.
func Integer(field string, value int32) (types.Integer, error) {
	integer, err := types.NewInteger(int(value))
	if err != nil {
		return types.Integer{}, fmt.Errorf(fieldError, field, err)
	}

	return integer, nil
}

// IdTagInfo returns the IdTagInfo of a proto IdTagInfo (section 7.27),
// checked by ocpp16types.
func IdTagInfo(field string, value *pb.IdTagInfo) (types.IdTagInfo, error) {
	if value == nil {
		return types.IdTagInfo{}, fmt.Errorf(fieldError, field, ErrUnspecified)
	}

	status, err := SpecValue(
		field+".status", value.GetStatus(), authorizationStatuses(),
	)
	if err != nil {
		return types.IdTagInfo{}, err
	}

	expiry, err := OptionalDateTime(field+".expiryDate", value.GetExpiryDate())
	if err != nil {
		return types.IdTagInfo{}, err
	}

	parent, err := OptionalIdToken(field+".parentIdTag", value.ParentIdTag)
	if err != nil {
		return types.IdTagInfo{}, err
	}

	info, err := types.NewIdTagInfo(types.IdTagInfoFields{
		ExpiryDate:  expiry,
		ParentIdTag: parent,
		Status:      status,
	})
	if err != nil {
		return types.IdTagInfo{}, fmt.Errorf(fieldError, field, err)
	}

	return info, nil
}

// OptionalDateTime returns nil for an unset timestamp, and the checked
// dateTime otherwise.
func OptionalDateTime(
	field string,
	value *timestamppb.Timestamp,
) (*types.DateTime, error) {
	if value == nil {
		return nil, nil //nolint:nilnil // nil means not sent.
	}

	dateTime, err := DateTime(field, value)
	if err != nil {
		return nil, err
	}

	return &dateTime, nil
}

// OptionalIdToken returns nil for an unset idTag, and the checked IdToken
// otherwise.
func OptionalIdToken(field string, value *string) (*types.IdToken, error) {
	if value == nil {
		return nil, nil //nolint:nilnil // nil means not sent.
	}

	token, err := IdToken(field, *value)
	if err != nil {
		return nil, err
	}

	return &token, nil
}

// IdToken returns the IdToken of an idTag (section 7.28), checked by
// ocpp16types.
func IdToken(field, value string) (types.IdToken, error) {
	text, err := types.NewCiString20Type(value)
	if err != nil {
		return types.IdToken{}, fmt.Errorf(fieldError, field, err)
	}

	return types.NewIdToken(text), nil
}

// RegistrationStatus returns the RegistrationStatus of a proto value
// (section 7.38).
func RegistrationStatus(
	field string,
	value pb.RegistrationStatus,
) (types.RegistrationStatus, error) {
	return SpecValue(field, value, registrationStatuses())
}

// DataTransferStatus returns the DataTransferStatus of a proto value
// (section 7.23).
func DataTransferStatus(
	field string,
	value pb.DataTransferStatus,
) (types.DataTransferStatus, error) {
	return SpecValue(field, value, dataTransferStatuses())
}

// DataTransferStatusProto returns the proto value of a DataTransferStatus
// (section 7.23).
func DataTransferStatusProto(
	value types.DataTransferStatus,
) pb.DataTransferStatus {
	return ProtoValue[pb.DataTransferStatus](value, dataTransferStatuses())
}

// Reason returns the proto value of an optional Reason (section 7.36).
func Reason(value *types.Reason) pb.Reason {
	return OptionalProtoValue[pb.Reason](value, reasons())
}

// MeterValues returns the proto form of meter values (section 7.33).
func MeterValues(values []types.MeterValue) []*pb.MeterValue {
	out := make([]*pb.MeterValue, len(values))

	for i, value := range values {
		out[i] = MeterValue(value)
	}

	return out
}

// MeterValue returns the proto form of a MeterValue (section 7.33).
func MeterValue(value types.MeterValue) *pb.MeterValue {
	return &pb.MeterValue{
		Timestamp:    Timestamp(value.Timestamp()),
		SampledValue: sampledValues(value.SampledValue()),
	}
}

// sampledValues returns the proto form of sampled values (section 7.43).
func sampledValues(values []types.SampledValue) []*pb.SampledValue {
	out := make([]*pb.SampledValue, len(values))

	for i, value := range values {
		out[i] = &pb.SampledValue{
			Value: value.Value(),
			Context: OptionalProtoValue[pb.ReadingContext](
				value.Context(), readingContexts(),
			),
			Format: OptionalProtoValue[pb.ValueFormat](
				value.Format(), valueFormats(),
			),
			Measurand: OptionalProtoValue[pb.Measurand](
				value.Measurand(), measurands(),
			),
			Phase: OptionalProtoValue[pb.Phase](value.Phase(), phases()),
			Location: OptionalProtoValue[pb.Location](
				value.Location(), locations(),
			),
			Unit: OptionalProtoValue[pb.UnitOfMeasure](
				value.Unit(), unitsOfMeasure(),
			),
		}
	}

	return out
}

// IdTag returns the text of an IdToken (section 7.28).
func IdTag(token types.IdToken) string {
	return token.Value().Value()
}

// text is a CiString of ocpp16types.
type text interface {
	Value() string
}

// OptionalText returns the text of an optional CiString, or nil.
func OptionalText[T text](value *T) *string {
	if value == nil {
		return nil
	}

	out := (*value).Value()

	return &out
}

// OptionalInt32 returns the number of an optional integer, or nil.
func OptionalInt32(value *types.Integer) *int32 {
	if value == nil {
		return nil
	}

	out := value.Value()

	return &out
}

// OptionalTimestamp returns the proto form of an optional dateTime, or nil.
func OptionalTimestamp(value *types.DateTime) *timestamppb.Timestamp {
	if value == nil {
		return nil
	}

	return Timestamp(*value)
}

// IdTagInfoProto returns the proto form of an optional IdTagInfo (section
// 7.27), or nil.
func IdTagInfoProto(value *types.IdTagInfo) *pb.IdTagInfo {
	if value == nil {
		return nil
	}

	var parent *string

	if token := value.ParentIdTag(); token != nil {
		tag := IdTag(*token)
		parent = &tag
	}

	return &pb.IdTagInfo{
		Status: ProtoValue[pb.AuthorizationStatus](
			value.Status(), authorizationStatuses(),
		),
		ExpiryDate:  OptionalTimestamp(value.ExpiryDate()),
		ParentIdTag: parent,
	}
}

// RegistrationStatusProto returns the proto value of a RegistrationStatus
// (section 7.38).
func RegistrationStatusProto(
	value types.RegistrationStatus,
) pb.RegistrationStatus {
	return ProtoValue[pb.RegistrationStatus](value, registrationStatuses())
}

// ChargePointErrorCode returns the proto value of a ChargePointErrorCode
// (section 7.6).
func ChargePointErrorCode(
	value types.ChargePointErrorCode,
) pb.ChargePointErrorCode {
	return ProtoValue[pb.ChargePointErrorCode](value, errorCodes())
}

// ChargePointStatus returns the proto value of a ChargePointStatus (section
// 7.7).
func ChargePointStatus(value types.ChargePointStatus) pb.ChargePointStatus {
	return ProtoValue[pb.ChargePointStatus](value, chargePointStatuses())
}
