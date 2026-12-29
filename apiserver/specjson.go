package apiserver

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/evcorehq/ocppapi/specjson"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/protobuf/proto"
)

// errNoMessage reports a value that is not a proto message. The gateway gives
// none for the services of this module.
var errNoMessage = errors.New("apiserver: not a proto message")

// specMarshaler is the runtime.Marshaler of the REST API. It reads and writes
// the JSON of the OCPP spec, with package specjson.
type specMarshaler struct{}

var _ runtime.Marshaler = specMarshaler{}

// Marshal implements runtime.Marshaler. An answer is a message. A line of a
// stream is an object with one message: a "result" or an "error".
func (specMarshaler) Marshal(value any) ([]byte, error) {
	switch given := value.(type) {
	case map[string]any:
		return marshalLine(given)
	case map[string]proto.Message:
		return marshalLine(given)
	default:
		return marshalMessage(value)
	}
}

// marshalLine returns the JSON of a line of a stream.
func marshalLine[V any](line map[string]V) ([]byte, error) {
	object := make(map[string]json.RawMessage, len(line))

	for name, value := range line {
		encoded, err := marshalMessage(value)
		if err != nil {
			return nil, err
		}

		object[name] = encoded
	}

	encoded, err := json.Marshal(object)
	if err != nil {
		return nil, fmt.Errorf("apiserver: stream: %w", err)
	}

	return encoded, nil
}

func marshalMessage(value any) ([]byte, error) {
	message, ok := value.(proto.Message)
	if !ok {
		return nil, fmt.Errorf("%w: %T", errNoMessage, value)
	}

	//nolint:wrapcheck // the error names its package.
	return specjson.Marshal(message)
}

// Unmarshal implements runtime.Marshaler.
func (m specMarshaler) Unmarshal(text []byte, value any) error {
	//nolint:wrapcheck // the error is the message of the status.
	return m.NewDecoder(bytes.NewReader(text)).Decode(value)
}

// NewDecoder implements runtime.Marshaler. The decoder returns io.EOF when
// source is empty: a request without a body.
//
//nolint:ireturn // runtime.Marshaler returns an interface.
func (specMarshaler) NewDecoder(source io.Reader) runtime.Decoder {
	decoder := json.NewDecoder(source)

	return runtime.DecoderFunc(func(value any) error {
		message, ok := value.(proto.Message)
		if !ok {
			return fmt.Errorf("%w: %T", errNoMessage, value)
		}

		var text json.RawMessage

		err := decoder.Decode(&text)
		if err != nil {
			return err //nolint:wrapcheck // the gateway looks for io.EOF.
		}

		return specjson.Unmarshal(text, message)
	})
}

// NewEncoder implements runtime.Marshaler.
//
//nolint:ireturn // runtime.Marshaler returns an interface.
func (m specMarshaler) NewEncoder(target io.Writer) runtime.Encoder {
	return runtime.EncoderFunc(func(value any) error {
		encoded, err := m.Marshal(value)
		if err != nil {
			return err
		}

		_, err = target.Write(encoded)

		return err //nolint:wrapcheck // the writer names its faults.
	})
}

// ContentType implements runtime.Marshaler.
func (specMarshaler) ContentType(any) string {
	return jsonType
}
