//go:build !unit && !integration

package pbconv_test

import (
	"encoding/json"
	"testing"

	"github.com/evcorehq/ocpp/grpc201/internal/pbconv"
	"github.com/evcorehq/ocpp/grpc201/internal/testutil"
	"github.com/evcorehq/ocppapi/ocpp201/messages"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/known/timestamppb"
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
	testutil.NoError(t, pbconv.FromJSON(want, message))

	got, err := pbconv.ToJSON(message)
	testutil.NoError(t, err)
	testutil.CheckJSON(t, got, want)
}

// A dateTime has at most 3 decimals (Part 2, section 2.1.4). A CSMS gives its
// clock in nanoseconds.
func TestToJSON_decimalsOfDateTime(t *testing.T) {
	t.Parallel()

	const seconds, nanoseconds = 1798538400, 123456789

	message := new(messages.HeartbeatResponse)
	message.CurrentTime = &timestamppb.Timestamp{
		Seconds: seconds, Nanos: nanoseconds,
	}

	got, err := pbconv.ToJSON(message)
	if err != nil {
		t.Fatal(err)
	}

	const want = `{"currentTime":"2026-12-29T10:00:00.123Z"}`
	if string(got) != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// A Timestamp that is not valid has no dateTime. It is not changed into one.
func TestToJSON_invalidTimestamp(t *testing.T) {
	t.Parallel()

	const noSeconds, twoSeconds = 0, 2e9

	message := new(messages.HeartbeatResponse)
	message.CurrentTime = &timestamppb.Timestamp{
		Seconds: noSeconds, Nanos: twoSeconds,
	}

	got, err := pbconv.ToJSON(message)
	if err == nil {
		t.Errorf("got %s, want an error", got)
	}
}

// RFC 3339 has the year 0000, and an offset can lead to a time before the year
// 1. The APIs start at the year 1.
func TestFromJSON_beforeYear1(t *testing.T) {
	t.Parallel()

	const want = `{"currentTime":"0001-01-01T00:00:00Z"}`

	for _, text := range []string{
		`{"currentTime":"0000-06-01T00:00:00Z"}`,
		`{"currentTime":"0001-01-01T00:00:00+01:00"}`,
	} {
		message := new(messages.HeartbeatResponse)
		testutil.NoError(t, pbconv.FromJSON(json.RawMessage(text), message))

		got, err := pbconv.ToJSON(message)
		testutil.NoError(t, err)
		testutil.CheckJSON(t, got, json.RawMessage(want))
	}
}
