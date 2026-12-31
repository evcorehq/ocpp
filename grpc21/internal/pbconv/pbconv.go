// Package pbconv converts the requests of OCPP 2.1 to the messages of the
// APIs.
package pbconv

import (
	"fmt"

	"github.com/evcorehq/ocpp/internal/pbjson"
	"github.com/evcorehq/ocpp21j"
	"google.golang.org/protobuf/proto"
)

// FromRequest sets the fields of message from a request of the spec, and
// returns message.
//
//nolint:ireturn // M is a type parameter, not an interface.
func FromRequest[Q ocpp21j.RequestPayload, M proto.Message](
	request Q,
	message M,
) (M, error) {
	payload, err := ocpp21j.EncodeRequest(request)
	if err != nil {
		return message, fmt.Errorf("encode %T: %w", request, err)
	}

	return message, pbjson.FromJSON(payload, message)
}
