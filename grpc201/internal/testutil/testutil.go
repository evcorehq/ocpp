// Package testutil holds what the functional tests of several packages use.
package testutil

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/evcorehq/ocpp201j"
)

// invalid is the message about a text that does not decode.
const invalid = "%s: %v"

// Sample is the payload of a message.
type Sample struct {
	// Full has every field of the spec.
	Full json.RawMessage `json:"full"`
	// Minimal has only the required fields.
	Minimal json.RawMessage `json:"minimal"`
}

// Payload returns the sample of the message, such as "ResetRequest". root is
// the path from the test to the folder that holds testdata.
func Payload(t *testing.T, root, message string) Sample {
	t.Helper()

	path := filepath.Join(root, "testdata", "payloads", message+".json")

	data, err := os.ReadFile(path) //nolint:gosec // a file of this module
	if err != nil {
		t.Fatalf("read the sample: %v", err)
	}

	var sample Sample

	err = json.Unmarshal(data, &sample)
	if err != nil {
		t.Fatalf(invalid, path, err)
	}

	return sample
}

// NoError stops the test when err is an error.
func NoError(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// CheckJSON fails the test unless got and want are the same JSON value. Text
// after the value fails the test too.
func CheckJSON(t *testing.T, got, want json.RawMessage) {
	t.Helper()

	if !reflect.DeepEqual(value(t, got), value(t, want)) {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func value(t *testing.T, text json.RawMessage) any {
	t.Helper()

	if !json.Valid(text) {
		t.Fatalf("not one valid JSON value: %s", text)
	}

	var decoded any

	decoder := json.NewDecoder(strings.NewReader(string(text)))
	decoder.UseNumber()

	err := decoder.Decode(&decoded)
	if err != nil {
		t.Fatalf(invalid, text, err)
	}

	return decoded
}

// Identity returns the Charging Station identity with the given value.
func Identity(t *testing.T, value string) ocpp201j.ChargingStationIdentity {
	t.Helper()

	identity, err := ocpp201j.NewChargingStationIdentity(value)
	if err != nil {
		t.Fatalf("identity %q: %v", value, err)
	}

	return identity
}

// Request returns the request of the spec in the JSON text.
//
//nolint:ireturn // Q is a type parameter, not an interface.
func Request[Q ocpp201j.RequestPayload](t *testing.T, text string) Q {
	t.Helper()

	request, err := ocpp201j.DecodeRequest[Q](json.RawMessage(text))
	if err != nil {
		t.Fatalf(invalid, text, err)
	}

	return request
}

// Response returns the response of the spec in the JSON text.
//
//nolint:ireturn // R is a type parameter, not an interface.
func Response[R ocpp201j.ResponsePayload](t *testing.T, text string) R {
	t.Helper()

	response, err := ocpp201j.DecodeResponse[R](json.RawMessage(text))
	if err != nil {
		t.Fatalf(invalid, text, err)
	}

	return response
}
