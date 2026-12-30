//go:build !unit && !integration

package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"strings"
	"testing"

	adminpb "github.com/evcorehq/ocppapi/admin"
	"github.com/evcorehq/ocppapi/gateway"
)

// What the certificate of the Charging Station holds.
const (
	certifiedSerial = "SN-0001"
	certifiedOwner  = "Example CPO"
)

// bootWithSerial returns a BootNotification with the serialNumber.
func bootWithSerial(serialNumber string) string {
	return `[2,"boot-1","BootNotification",{"reason":"PowerUp",` +
		`"chargingStation":{"model":"SingleSocket","vendorName":"VendorX",` +
		`"serialNumber":"` + serialNumber + `"}}]`
}

// connectWithCertificate creates the station on security profile 3, and opens
// its connection with a certificate that fits.
func (fix fixture) connectWithCertificate(t *testing.T) {
	t.Helper()

	const clientCertificate = 3

	_, err := fix.admin.CreateStation(
		t.Context(), &adminpb.CreateStationRequest{
			StationId:        stationID,
			SecurityProfile:  clientCertificate,
			AuthorizationKey: nil,
			CertificateSubject: &adminpb.CertificateSubject{
				SerialNumber:     certifiedSerial,
				OrganizationName: certifiedOwner,
			},
			BasicAuthPassword: nil,
		},
	)
	if err != nil {
		t.Fatalf("CreateStation: %v", err)
	}

	msg := fix.envelope()
	msg.Subprotocol = ""
	msg.Body = &gateway.GatewayMessage_Connect{
		Connect: &gateway.Connect{ //nolint:exhaustruct_v5 // deprecated field
			Subprotocols:       fix.offered,
			Tls:                true,
			ClientCertificates: [][]byte{stationCertificate(t)},
			Authorization:      "",
		},
	}
	fix.gateway.publish(t, msg)

	got := fix.gateway.receive(t).GetConnectResult()
	if got.GetAccepted().GetSubprotocol() != fix.version {
		t.Fatalf("ConnectResult %v, want accepted with %s", got, fix.version)
	}
}

// stationCertificate returns the certificate of the station, in DER.
func stationCertificate(t *testing.T) []byte {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}

	template := new(x509.Certificate)
	template.SerialNumber = new(big.Int)
	template.Subject = pkix.Name{ //nolint:exhaustruct_v5 // CN and O
		CommonName:   certifiedSerial,
		Organization: []string{certifiedOwner},
	}

	encoded, err := x509.CreateCertificate(
		rand.Reader, template, template, key.Public(), key,
	)
	if err != nil {
		t.Fatalf("CreateCertificate: %v", err)
	}

	return encoded
}

// A serialNumber that is not the commonName of the certificate, or none, gets
// an error, and the core closes the connection (B01.FR.11 and B01.FR.12).
func TestCore201_ClosesOtherSerialNumber(t *testing.T) {
	t.Parallel()

	for name, call := range map[string]string{
		"other serial number": bootWithSerial("SN-0002"),
		"no serial number":    bootCall201,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fix := newFixture201(t)
			fix.connectWithCertificate(t)
			fix.frame(t, call)

			if got := fix.sent(t); !strings.Contains(got, `"SecurityError"`) {
				t.Errorf("sent %s, want SecurityError", got)
			}

			wantPolicyViolation(t, fix.gateway.receive(t))
		})
	}
}

// wantPolicyViolation checks that the core closes the connection.
func wantPolicyViolation(t *testing.T, got *gateway.CoreMessage) {
	t.Helper()

	const policyViolation = 1008

	if got.GetClose().GetCode() != policyViolation {
		t.Errorf("got %v, want Close 1008", got)
	}
}

// The serialNumber of the certificate is right. A payload that breaks a rule
// gets the answer of the dispatcher.
func TestCore201_KeepsConnection(t *testing.T) {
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

			fix := newFixture201(t)
			fix.connectWithCertificate(t)
			fix.wantAnswer(t, test.call, test.want)
			// The next answer shows that the connection is still open.
			fix.wantAnswer(t, heartbeatCall201, `"hb-1"`)
		})
	}
}

// wantAnswer sends call, and checks that the answer holds want.
func (fix fixture) wantAnswer(t *testing.T, call, want string) {
	t.Helper()
	fix.frame(t, call)

	if got := fix.sent(t); !strings.Contains(got, want) {
		t.Errorf("sent %s, want %s", got, want)
	}
}
