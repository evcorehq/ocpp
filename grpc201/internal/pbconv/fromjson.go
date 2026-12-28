package pbconv

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/evcorehq/ocpp201j"
	"github.com/evcorehq/ocppapi/ocpp201/types"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// wrapDecode is the format of the error of a value that is not the JSON of its
// field.
const wrapDecode = "decode: %w"

// FromJSON sets the fields of message from the JSON of the spec. The JSON
// comes from ocpp201j, so it holds no fault of a Charging Station.
func FromJSON(payload json.RawMessage, message proto.Message) error {
	return fromObject(payload, message.ProtoReflect())
}

// FromRequest sets the fields of message from a request of the spec, and
// returns message.
//
//nolint:ireturn // M is a type parameter, not an interface.
func FromRequest[Q ocpp201j.RequestPayload, M proto.Message](
	request Q,
	message M,
) (M, error) {
	payload, err := ocpp201j.EncodeRequest(request)
	if err != nil {
		return message, fmt.Errorf("encode %T: %w", request, err)
	}

	return message, FromJSON(payload, message)
}

func fromObject(
	payload json.RawMessage,
	message protoreflect.Message,
) error {
	var object map[string]json.RawMessage

	err := json.Unmarshal(payload, &object)
	if err != nil {
		return fmt.Errorf(wrapDecode, err)
	}

	fields := message.Descriptor().Fields()

	for name, raw := range object {
		field := fields.ByJSONName(name)
		if field == nil {
			continue
		}

		err = setField(message, field, raw)
		if err != nil {
			return fmt.Errorf(wrapField, name, err)
		}
	}

	return nil
}

func setField(
	message protoreflect.Message,
	field protoreflect.FieldDescriptor,
	raw json.RawMessage,
) error {
	if field.IsList() {
		return setList(message.Mutable(field).List(), field, raw)
	}

	value, err := fromValue(message.NewField(field), field, raw)
	if err != nil {
		return err
	}

	message.Set(field, value)

	return nil
}

func setList(
	list protoreflect.List,
	field protoreflect.FieldDescriptor,
	raw json.RawMessage,
) error {
	var items []json.RawMessage

	err := json.Unmarshal(raw, &items)
	if err != nil {
		return fmt.Errorf(wrapDecode, err)
	}

	for index, item := range items {
		value, err := fromValue(list.NewElement(), field, item)
		if err != nil {
			return fmt.Errorf("[%d]: %w", index, err)
		}

		list.Append(value)
	}

	return nil
}

// fromValue returns the value in raw. empty is a new value of the field.
func fromValue(
	empty protoreflect.Value,
	field protoreflect.FieldDescriptor,
	raw json.RawMessage,
) (protoreflect.Value, error) {
	switch field.Kind() { //nolint:exhaustive // the kinds of the protos
	case protoreflect.MessageKind:
		return fromMessage(empty, field, raw)
	case protoreflect.EnumKind:
		return fromEnum(field.Enum(), raw)
	case protoreflect.StringKind:
		return fromText(field, raw)
	case protoreflect.BoolKind:
		return scalar[bool](raw)
	case protoreflect.Int32Kind:
		return scalar[int32](raw)
	default:
		return empty, fmt.Errorf("%w %s", errKind, field.Kind())
	}
}

// scalar returns the T in raw.
func scalar[T string | bool | int32](
	raw json.RawMessage,
) (protoreflect.Value, error) {
	var value T

	err := json.Unmarshal(raw, &value)
	if err != nil {
		return protoreflect.Value{}, fmt.Errorf(wrapDecode, err)
	}

	return protoreflect.ValueOf(value), nil
}

func fromText(
	field protoreflect.FieldDescriptor,
	raw json.RawMessage,
) (protoreflect.Value, error) {
	if encodingOf(field) != types.Encoding_ENCODING_UNSPECIFIED {
		return protoreflect.ValueOfString(string(raw)), nil
	}

	return scalar[string](raw)
}

func fromMessage(
	empty protoreflect.Value,
	field protoreflect.FieldDescriptor,
	raw json.RawMessage,
) (protoreflect.Value, error) {
	if field.Message().FullName() == timestampName {
		return fromDateTime(raw)
	}

	return empty, fromObject(raw, empty.Message())
}

func fromDateTime(raw json.RawMessage) (protoreflect.Value, error) {
	var moment time.Time

	err := json.Unmarshal(raw, &moment)
	if err != nil {
		return protoreflect.Value{}, fmt.Errorf(wrapDecode, err)
	}

	return protoreflect.ValueOfMessage(
		timestamppb.New(moment).ProtoReflect(),
	), nil
}

func fromEnum(
	enum protoreflect.EnumDescriptor,
	raw json.RawMessage,
) (protoreflect.Value, error) {
	var text string

	err := json.Unmarshal(raw, &text)
	if err != nil {
		return protoreflect.Value{}, fmt.Errorf(wrapDecode, err)
	}

	for index := range enum.Values().Len() {
		value := enum.Values().Get(index)
		if value.Number() != unspecified && specValueOf(value) == text {
			return protoreflect.ValueOfEnum(value.Number()), nil
		}
	}

	return protoreflect.Value{}, fmt.Errorf("%w: %q", errEnum, text)
}
