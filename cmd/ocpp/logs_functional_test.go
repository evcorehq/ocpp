//go:build !unit && !integration

package main

import (
	"strings"
	"testing"
	"time"
)

// A log line names the field and the rule, and no value of the station
// (ADR 0037): the value can be a PIN, which is in no logging (OCPP 2.0.1 and
// 2.1, C04.FR.04).
func TestFrame_logsNoValue(t *testing.T) {
	t.Parallel()

	const pin = "482913"

	for name, frame := range map[string]string{
		"CALL with a wrong type": `[2,"a1","Authorize",` +
			`{"idToken":{"idToken":482913,"type":"KeyCode"}}]`,
		"CALL with a wrong value": `[2,"a1","Authorize",` +
			`{"idToken":{"idToken":"x","type":"482913"}}]`,
		"CALL that is no JSON": `[2,"a1","Authorize",{"idToken":"482913"]`,
		"CALLRESULT":           `[3,"a1",{"idToken":"482913"}]`,
		"CALLERROR":            `[4,"a1","InternalError","482913",{}]`,
		"CALLRESULTERROR":      `[5,"a1","InternalError","482913",{}]`,
		"SEND": `[6,"a1","NotifyPeriodicEventStream",` +
			`{"id":"482913"}]`,
	} {
		for _, version := range []string{ocpp16, ocpp201, ocpp21} {
			logs := logsOf(t, version, frame)
			if strings.Contains(logs, pin) {
				t.Errorf("%s of %s: %s", name, version, logs)
			}
		}
	}
}

// logsOf returns what the core logs when a station of the version sends frame.
func logsOf(t *testing.T, version, frame string) string {
	t.Helper()

	record := newRecording()
	test := newBench(t, version, noRecord(), record.logger(), keepStores)

	err := test.runner.Open(t.Context(), sessionOf(test.conn))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	test.frame(t, frame, time.Now())

	return record.logs.String()
}
