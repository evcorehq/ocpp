package pbconv

import (
	"errors"
	"fmt"
)

// ErrUnspecified is returned when a required enum field is UNSPECIFIED or
// holds a number that is not a spec value.
var ErrUnspecified = errors.New("pbconv: not a spec value")

const (
	// unspecified is the number of UNSPECIFIED in every ocppapi enum.
	unspecified = 0
	// enumOffset is the number of the first spec value of an ocppapi enum.
	enumOffset = 1
)

// protoNumber is the Go type of an ocppapi enum.
type protoNumber interface{ ~int32 }

// SpecValue returns the spec value of a proto enum number, from the spec's
// ordered list of values.
//
//nolint:ireturn // S and P are type parameters, not interfaces.
func SpecValue[S ~string, P protoNumber](field string, value P, all []S) (
	S,
	error,
) {
	index := int(value) - enumOffset
	if index < unspecified || index >= len(all) {
		var zero S

		return zero, fmt.Errorf("%s %d: %w", field, value, ErrUnspecified)
	}

	return all[index], nil
}

// OptionalSpecValue returns nil for UNSPECIFIED, and the spec value
// otherwise.
func OptionalSpecValue[S ~string, P protoNumber](
	field string,
	value P,
	all []S,
) (*S, error) {
	if value == unspecified {
		return nil, nil //nolint:nilnil // nil means not sent.
	}

	spec, err := SpecValue(field, value, all)
	if err != nil {
		return nil, err
	}

	return &spec, nil
}

// ProtoValue returns the proto enum number of a spec value, or UNSPECIFIED
// when the value is not in the list.
//
//nolint:ireturn // S and P are type parameters, not interfaces.
func ProtoValue[P protoNumber, S ~string](value S, all []S) P {
	for i, spec := range all {
		if spec == value {
			return P(i + enumOffset)
		}
	}

	return unspecified
}

// OptionalProtoValue returns UNSPECIFIED for nil, and the proto enum number
// otherwise.
//
//nolint:ireturn // S and P are type parameters, not interfaces.
func OptionalProtoValue[P protoNumber, S ~string](value *S, all []S) P {
	if value == nil {
		return unspecified
	}

	return ProtoValue[P](*value, all)
}
