//go:build !unit && !integration

package pbconv_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/evcorehq/ocpp/grpc201/internal/pbconv"
	"github.com/evcorehq/ocpp/grpc201/internal/testutil"
	"github.com/evcorehq/ocppapi/ocpp201/command"
	"github.com/evcorehq/ocppapi/ocpp201/messages"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

// root is the path to the root of the module.
const root = "../.."

// newMessage returns a new message of the APIs with the name.
//
//nolint:ireturn // The registry gives a message as an interface.
func newMessage(t *testing.T, name string) proto.Message {
	t.Helper()

	for _, file := range []protoreflect.FileDescriptor{
		messages.File_ocppapi_ocpp201_messages_v1_messages_proto,
		command.File_ocppapi_ocpp201_command_v1_command_proto,
	} {
		found := file.Messages().ByName(protoreflect.Name(name))
		if found == nil {
			continue
		}

		message, err := protoregistry.GlobalTypes.FindMessageByName(
			found.FullName(),
		)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		return message.New().Interface()
	}

	t.Fatalf("no message %s", name)

	return nil
}

// Every message of the APIs keeps every field of the spec, in both
// directions.
func TestFromJSON_ToJSON(t *testing.T) {
	t.Parallel()

	files, err := os.ReadDir(root + "/testdata/payloads")
	testutil.NoError(t, err)

	for _, file := range files {
		name := strings.TrimSuffix(file.Name(), ".json")

		t.Run(name, func(t *testing.T) {
			t.Parallel()

			sample := testutil.Payload(t, root, name)
			roundTrip(t, name, sample.Full)
			roundTrip(t, name, sample.Minimal)
		})
	}
}

func roundTrip(t *testing.T, name string, want json.RawMessage) {
	t.Helper()

	message := newMessage(t, name)
	testutil.NoError(t, pbconv.FromJSON(want, message))

	got, err := pbconv.ToJSON(message)
	testutil.NoError(t, err)
	testutil.CheckJSON(t, got, want)
}
