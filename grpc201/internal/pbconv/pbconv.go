// Package pbconv converts the messages of the OCPP 2.0.1 APIs to the JSON of
// the spec and back, with package specjson of ocppapi.
//
// The package checks no rule of the spec. The caller checks the JSON with
// ocpp201j: after [ToJSON], and before [FromJSON].
package pbconv

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/evcorehq/ocpp201j"
	"github.com/evcorehq/ocppapi/specjson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// ToJSON returns the message as the JSON of the spec. A dateTime has at most 3
// decimals (Part 2, section 2.1.4), so a finer one is cut.
func ToJSON(message proto.Message) (json.RawMessage, error) {
	message = proto.Clone(message)
	cutTimes(message.ProtoReflect())

	encoded, err := specjson.Marshal(message)
	if err != nil {
		return nil, fmt.Errorf("encode %T: %w", message, err)
	}

	return encoded, nil
}

// cutTimes cuts each dateTime in message to milliseconds.
func cutTimes(message protoreflect.Message) {
	stamp, ok := message.Interface().(*timestamppb.Timestamp)
	if ok {
		// Wrong nanoseconds stay, so that Marshal refuses them.
		if stamp.CheckValid() == nil {
			stamp.Nanos -= stamp.GetNanos() % int32(time.Millisecond)
		}

		return
	}

	message.Range(func(
		field protoreflect.FieldDescriptor, value protoreflect.Value,
	) bool {
		if field.Message() != nil {
			cutField(field, value)
		}

		return true
	})
}

// cutField cuts each dateTime in value, which holds one message or a list.
func cutField(field protoreflect.FieldDescriptor, value protoreflect.Value) {
	if !field.IsList() {
		cutTimes(value.Message())

		return
	}

	for index := range value.List().Len() {
		cutTimes(value.List().Get(index).Message())
	}
}

// FromJSON sets the fields of message from the JSON of the spec. The JSON
// comes from ocpp201j, so it holds no fault of a Charging Station. A dateTime
// before the year 1 becomes the first one that the APIs can hold.
func FromJSON(payload json.RawMessage, message proto.Message) error {
	err := specjson.Unmarshal(payload, message)
	if err != nil {
		return fmt.Errorf("decode %T: %w", message, err)
	}

	return nil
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
