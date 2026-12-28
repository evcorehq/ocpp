//go:build !unit && !integration

package main

import (
	"strings"
	"testing"
)

// A serialNumber that is not the commonName of the certificate gets an error,
// and the core closes the connection (B01.FR.11 and B01.FR.12).
func TestCore21_ClosesOtherSerialNumber(t *testing.T) {
	t.Parallel()

	const policyViolation = 1008

	fix := newFixture21(t)
	fix.connectWithCertificate(t)
	fix.frame(t, bootWithSerial("SN-0002"))

	if got := fix.sent(t); !strings.Contains(got, `"SecurityError"`) {
		t.Errorf("sent %s, want SecurityError", got)
	}

	got := fix.gateway.receive(t)
	if got.GetClose().GetCode() != policyViolation {
		t.Errorf("got %v, want Close 1008", got)
	}
}

// The serialNumber of the certificate is right, and so is none: the field is
// optional. A payload that breaks a rule gets the answer of the dispatcher.
func TestCore21_KeepsConnection(t *testing.T) {
	t.Parallel()

	tests := map[string]struct{ call, want string }{
		"same serial number": {
			call: bootWithSerial(certifiedSerial), want: bootAnswered,
		},
		"no serial number": {call: bootCall21, want: bootAnswered},
		"bad payload": {
			call: `[2,"boot-1","BootNotification",{}]`, want: `[4,"boot-1",`,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fix := newFixture21(t)
			fix.connectWithCertificate(t)
			fix.wantAnswer(t, test.call, test.want)
			// The next answer shows that the connection is still open.
			fix.wantAnswer(t, heartbeatCall21, `"hb-1"`)
		})
	}
}
