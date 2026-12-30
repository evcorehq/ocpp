package pbconv

import (
	"errors"
	"fmt"

	pb "github.com/evcorehq/ocppapi/ocpp16/types"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// ErrUnspecified is returned when a required enum field is UNSPECIFIED or
// holds a number that is not a spec value.
var ErrUnspecified = errors.New("pbconv: not a spec value")

// unspecified is the number of UNSPECIFIED in every ocppapi enum.
const unspecified = 0

// protoEnum is an enum of ocppapi.
type protoEnum interface {
	~int32
	protoreflect.Enum
}

// SpecValue returns the spec value of a proto enum value: its option
// spec_value.
//
//nolint:ireturn // S and P are type parameters, not interfaces.
func SpecValue[S ~string, P protoEnum](field string, value P) (S, error) {
	found := value.Descriptor().Values().ByNumber(value.Number())
	if found == nil || found.Number() == unspecified {
		return "", fmt.Errorf("%s %d: %w", field, value, ErrUnspecified)
	}

	return S(specValueOf(found)), nil
}

// ProtoValue returns the proto enum value with the spec value, or UNSPECIFIED
// when there is none.
//
//nolint:ireturn // S and P are type parameters, not interfaces.
func ProtoValue[P protoEnum, S ~string](value S) P {
	var none P

	values := none.Descriptor().Values()

	for index := range values.Len() {
		found := values.Get(index)
		if specValueOf(found) == string(value) {
			return P(found.Number())
		}
	}

	return none
}

// OptionalProtoValue returns UNSPECIFIED for nil, and the proto enum value
// otherwise.
//
//nolint:ireturn // S and P are type parameters, not interfaces.
func OptionalProtoValue[P protoEnum, S ~string](value *S) P {
	if value == nil {
		return unspecified
	}

	return ProtoValue[P](*value)
}

// specValueOf returns the option spec_value of an enum value. UNSPECIFIED has
// an empty one.
func specValueOf(value protoreflect.EnumValueDescriptor) string {
	return fmt.Sprint(proto.GetExtension(value.Options(), pb.E_SpecValue))
}
