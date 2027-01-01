package main

import (
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"strings"
	"testing"

	"github.com/coder/websocket"
)

// dialStation connects the station to the gateway on address, with security
// profile 1. The password is the bytes that the hexadecimal key stands for
// (OCPP 1.6 Security Whitepaper, A00.FR.205).
func dialStation(
	t *testing.T, address, station, key string,
) *websocket.Conn {
	t.Helper()

	password, err := hex.DecodeString(key)
	if err != nil {
		t.Fatalf("key: %v", err)
	}

	options := new(websocket.DialOptions)
	options.Subprotocols = []string{"ocpp1.6"}
	options.HTTPHeader = http.Header{"Authorization": {
		"Basic " + base64.StdEncoding.EncodeToString(
			append([]byte(station+":"), password...),
		),
	}}

	//nolint:bodyclose // No body after an upgrade.
	conn, _, err := websocket.Dial(
		t.Context(), "ws://"+address+"/"+station, options,
	)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}

	t.Cleanup(func() { _ = conn.CloseNow() })

	return conn
}

// wantBoot sends a BootNotification and checks the answer of a core
// without a Decider.
func wantBoot(t *testing.T, conn *websocket.Conn) {
	t.Helper()

	err := conn.Write(t.Context(), websocket.MessageText, []byte(
		`[2,"boot-1","BootNotification",{`+
			`"chargePointVendor":"VendorX","chargePointModel":"SingleSocket"}]`,
	))
	if err != nil {
		t.Fatalf("Write: %v", err)
	}

	_, answer, err := conn.Read(t.Context())
	if err != nil {
		t.Fatalf("Read: %v", err)
	}

	if !strings.HasPrefix(string(answer), `[3,"boot-1",`) ||
		!strings.Contains(string(answer), `"status":"Pending"`) {
		t.Errorf("answer = %s, want a BootNotification.conf", answer)
	}
}
