package apiserver

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"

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
		return nil, noMessage(value)
	}

	//nolint:wrapcheck // the error names its package.
	return specjson.Marshal(message)
}

// Unmarshal implements runtime.Marshaler.
func (m specMarshaler) Unmarshal(text []byte, value any) error {
	//nolint:wrapcheck // the error is the message of the status.
	return m.NewDecoder(bytes.NewReader(text)).Decode(value)
}

// errTrailing reports text that follows the message in a body.
var errTrailing = errors.New("apiserver: text after the message")

// noBody is the message of a request without a body.
const noBody = "{}"

// NewDecoder implements runtime.Marshaler. A request without a body has no
// field, so its message is refused when it needs one. The decoder never
// returns io.EOF, because the gateway takes that for a valid request. A body
// holds one message, and nothing after it.
//
//nolint:ireturn // runtime.Marshaler returns an interface.
func (specMarshaler) NewDecoder(source io.Reader) runtime.Decoder {
	decoder := json.NewDecoder(source)

	return runtime.DecoderFunc(func(value any) error {
		var text json.RawMessage

		err := decoder.Decode(&text)

		switch {
		case errors.Is(err, io.EOF):
			return unmarshal([]byte(noBody), value)
		case err != nil:
			return err //nolint:wrapcheck // the message of the status.
		}

		_, err = decoder.Token()
		if !errors.Is(err, io.EOF) {
			return errTrailing
		}

		return unmarshal(text, value)
	})
}

// unmarshal reads text into value: a message, or the address of a message
// field, for an operation whose body is one field of its request.
func unmarshal(text []byte, value any) error {
	message, isMessage := value.(proto.Message)
	if isMessage {
		//nolint:wrapcheck // the error names its field.
		return specjson.Unmarshal(text, message)
	}

	address := reflect.ValueOf(value)
	if address.Kind() != reflect.Pointer ||
		address.Elem().Kind() != reflect.Pointer {
		return noMessage(value)
	}

	field := reflect.New(address.Type().Elem().Elem())

	message, isMessage = reflect.TypeAssert[proto.Message](field)
	if !isMessage {
		return noMessage(value)
	}

	address.Elem().Set(field)

	//nolint:wrapcheck // the error names its field.
	return specjson.Unmarshal(text, message)
}

// noMessage returns the error for a value that is not a proto message.
func noMessage(value any) error {
	return fmt.Errorf("%w: %T", errNoMessage, value)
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
