//go:build !unit && !integration

package main

import (
	"strings"
	"testing"
)

// A serialNumber that is not the commonName of the certificate, or none, gets
// an error, and the core closes the connection (B01.FR.11 and B01.FR.12).
func TestCore21_ClosesOtherSerialNumber(t *testing.T) {
	t.Parallel()

	for name, call := range map[string]string{
		"other serial number": bootWithSerial("SN-0002"),
		"no serial number":    bootCall21,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fix := newFixture21(t)
			fix.connectWithCertificate(t)
			fix.frame(t, call)

			if got := fix.sent(t); !strings.Contains(got, `"SecurityError"`) {
				t.Errorf("sent %s, want SecurityError", got)
			}

			wantPolicyViolation(t, fix.gateway.receive(t))
		})
	}
}

// The serialNumber of the certificate is right. A payload that breaks a rule
// gets the answer of the dispatcher.
func TestCore21_KeepsConnection(t *testing.T) {
	t.Parallel()

	tests := map[string]struct{ call, want string }{
		"same serial number": {
			call: bootWithSerial(certifiedSerial), want: bootAnswered,
		},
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
