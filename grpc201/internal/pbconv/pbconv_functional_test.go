//go:build !unit && !integration

package pbconv_test

import (
	"encoding/json"
	"testing"

	"github.com/evcorehq/ocpp/grpc201/internal/pbconv"
	"github.com/evcorehq/ocpp/grpc201/internal/testutil"
	"github.com/evcorehq/ocpp/internal/pbjson"
	"github.com/evcorehq/ocpp201j"
	"github.com/evcorehq/ocpp201messages/bootnotification"
	"github.com/evcorehq/ocppapi/ocpp201/messages"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

// root is the path to the root of the module.
const root = "../.."

// newMessage returns a new message of the APIs.
//
//nolint:ireturn // The registry gives a message as an interface.
func newMessage(t *testing.T, name protoreflect.FullName) proto.Message {
	t.Helper()

	message, err := protoregistry.GlobalTypes.FindMessageByName(name)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}

	return message.New().Interface()
}

// Every message of the APIs keeps every field of the spec, in both
// directions.
func TestFromJSON_ToJSON(t *testing.T) {
	t.Parallel()

	known := messages.File_ocppapi_ocpp201_messages_v1_messages_proto.Messages()

	for index := range known.Len() {
		name := known.Get(index).FullName()

		t.Run(string(name.Name()), func(t *testing.T) {
			t.Parallel()

			sample := testutil.Payload(t, root, string(name.Name()))
			roundTrip(t, name, sample.Full)
			roundTrip(t, name, sample.Minimal)
		})
	}
}

func roundTrip(
	t *testing.T,
	name protoreflect.FullName,
	want json.RawMessage,
) {
	t.Helper()

	message := newMessage(t, name)
	testutil.NoError(t, pbjson.FromJSON(want, message))

	got, err := pbjson.ToJSON(message)
	testutil.NoError(t, err)
	testutil.CheckJSON(t, got, want)
}

// A request of the spec keeps every field too. The zero request is no valid
// one.
func TestFromRequest(t *testing.T) {
	t.Parallel()

	want := testutil.Payload(t, root, "BootNotificationRequest").Full

	request, err := ocpp201j.DecodeRequest[bootnotification.Request](want)
	testutil.NoError(t, err)

	message, err := pbconv.FromRequest(
		request, new(messages.BootNotificationRequest),
	)
	testutil.NoError(t, err)

	got, err := pbjson.ToJSON(message)
	testutil.NoError(t, err)
	testutil.CheckJSON(t, got, want)

	_, err = pbconv.FromRequest(
		bootnotification.Request{}, new(messages.BootNotificationRequest),
	)
	if err == nil {
		t.Error("the zero request: no error")
	}
}
