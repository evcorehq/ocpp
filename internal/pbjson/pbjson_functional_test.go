//go:build !unit && !integration

package pbjson_test

import (
	"encoding/json"
	"testing"

	"github.com/evcorehq/ocpp/internal/pbjson"
	"github.com/evcorehq/ocppapi/ocpp21/messages"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// A dateTime has at most 3 decimals (Part 2, section 2.1.4). A CSMS gives its
// clock in nanoseconds.
func TestToJSON_decimalsOfDateTime(t *testing.T) {
	t.Parallel()

	const seconds, nanoseconds = 1798538400, 123456789

	message := new(messages.HeartbeatResponse)
	message.CurrentTime = &timestamppb.Timestamp{
		Seconds: seconds, Nanos: nanoseconds,
	}

	got, err := pbjson.ToJSON(message)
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

	got, err := pbjson.ToJSON(message)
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

		err := pbjson.FromJSON(json.RawMessage(text), message)
		if err != nil {
			t.Fatal(err)
		}

		got, err := pbjson.ToJSON(message)
		if err != nil || string(got) != want {
			t.Errorf("got %s, %v, want %s", got, err, want)
		}
	}
}
