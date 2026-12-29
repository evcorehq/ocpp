// Package pbconv converts the messages of the OCPP 2.0.1 APIs to the JSON of
// the spec and back.
//
// The protos of evcorehq/ocppapi have the names of the spec, and two options
// say the rest: spec_value is the spec value of an enumeration value, and
// encoding marks a string that holds a decimal or JSON text. So one pair of
// functions converts every message, and no message needs code of its own.
//
// The package checks no rule of the spec. The caller checks the JSON with
// ocpp201j: after [ToJSON], and before [FromJSON].
package pbconv

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/evcorehq/ocppapi/ocpp201/types"
	types21 "github.com/evcorehq/ocppapi/ocpp21/types"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	// stationId is the field that names the Charging Station in a request
	// of an API. It is not a field of the spec.
	stationId = "station_id"
	// timestampName is the full name of the message of a dateTime.
	timestampName = "google.protobuf.Timestamp"
	// unspecified is the number of the enumeration value for "not given".
	unspecified = 0
	// wrapField names the field of an error.
	wrapField = "%s: %w"
)

var (
	errEnum  = errors.New("not a value of the enumeration")
	errKind  = errors.New("no conversion for the type")
	errValue = errors.New("not a JSON value")
)

// ToJSON returns the message as the JSON of the spec. It leaves out the field
// station_id, a field that is not set, an empty list and an enumeration value
// UNSPECIFIED. A required number, text or boolean is always there.
func ToJSON(message proto.Message) (json.RawMessage, error) {
	object, err := toObject(message.ProtoReflect())
	if err != nil {
		return nil, err
	}

	encoded, err := json.Marshal(object)
	if err != nil {
		return nil, fmt.Errorf("encode: %w", err)
	}

	return encoded, nil
}

func toObject(message protoreflect.Message) (map[string]any, error) {
	object := make(map[string]any)
	fields := message.Descriptor().Fields()

	for index := range fields.Len() {
		field := fields.Get(index)
		if field.Name() == stationId || omitted(message, field) {
			continue
		}

		value, err := toField(message.Get(field), field)
		if err != nil {
			return nil, fmt.Errorf(wrapField, field.JSONName(), err)
		}

		object[field.JSONName()] = value
	}

	return object, nil
}

// omitted reports whether the JSON leaves out the field.
func omitted(
	message protoreflect.Message,
	field protoreflect.FieldDescriptor,
) bool {
	mayOmit := field.HasPresence() || field.IsList() ||
		field.Kind() == protoreflect.EnumKind

	return mayOmit && !message.Has(field)
}

func toField(
	value protoreflect.Value,
	field protoreflect.FieldDescriptor,
) (any, error) {
	if !field.IsList() {
		return toValue(value, field)
	}

	list := value.List()
	items := make([]any, list.Len())

	for index := range items {
		item, err := toValue(list.Get(index), field)
		if err != nil {
			return nil, fmt.Errorf("[%d]: %w", index, err)
		}

		items[index] = item
	}

	return items, nil
}

// toValue returns one value as json.Marshal takes it.
func toValue(
	value protoreflect.Value,
	field protoreflect.FieldDescriptor,
) (any, error) {
	switch field.Kind() { //nolint:exhaustive // the kinds of the protos
	case protoreflect.MessageKind:
		return toMessage(value.Message())
	case protoreflect.EnumKind:
		return specValue(field.Enum(), value.Enum())
	case protoreflect.StringKind:
		return toText(value.String(), field)
	case protoreflect.BoolKind, protoreflect.Int32Kind:
		return value.Interface(), nil
	default:
		return nil, fmt.Errorf("%w %s", errKind, field.Kind())
	}
}

// toMessage returns a message. A dateTime has at most 3 decimals (Part 2,
// section 2.1.4), so a finer time is cut.
func toMessage(message protoreflect.Message) (any, error) {
	if at, ok := message.Interface().(*timestamppb.Timestamp); ok {
		return at.AsTime().Truncate(time.Millisecond).
			Format(time.RFC3339Nano), nil
	}

	return toObject(message)
}

// toText returns a string field: a number for a decimal, a JSON value for
// JSON text.
func toText(text string, field protoreflect.FieldDescriptor) (any, error) {
	if !isEncoded(field) {
		return text, nil
	}

	if !json.Valid([]byte(text)) {
		return nil, errValue
	}

	return json.RawMessage(text), nil
}

func specValue(
	enum protoreflect.EnumDescriptor,
	number protoreflect.EnumNumber,
) (string, error) {
	value := enum.Values().ByNumber(number)
	if value == nil {
		return "", fmt.Errorf("%w: %d", errEnum, number)
	}

	return specValueOf(value), nil
}

// specValueOf returns the spec value of an enumeration value. The Data API
// gives a variable of OCPP 2.0.1 in the form of OCPP 2.1, whose protos have
// options of their own.
func specValueOf(value protoreflect.EnumValueDescriptor) string {
	options := value.Options()
	if proto.HasExtension(options, types21.E_SpecValue) {
		return fmt.Sprint(proto.GetExtension(options, types21.E_SpecValue))
	}

	return fmt.Sprint(proto.GetExtension(options, types.E_SpecValue))
}

// isEncoded reports whether a string field holds a decimal or JSON text.
func isEncoded(field protoreflect.FieldDescriptor) bool {
	options := field.Options()

	return proto.HasExtension(options, types.E_Encoding) ||
		proto.HasExtension(options, types21.E_Encoding)
}
