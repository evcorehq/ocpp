//go:build !unit && !integration

package main

import (
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/coder/websocket"
)

// wantAnswer sends a CALL and checks the start of its answer.
func wantAnswer(
	t *testing.T, station *websocket.Conn, call, want string,
) {
	t.Helper()

	err := station.Write(t.Context(), websocket.MessageText, []byte(call))
	if err != nil {
		t.Fatal(err)
	}

	_, answer, err := station.Read(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasPrefix(string(answer), want) {
		t.Errorf("%s:\n got %s\nwant %s...", call, answer, want)
	}
}

// A Charge Point boots, charges once and gets an answer to each
// message. The engine refuses the field "note", which OCPP 1.6 does not
// define, and goes on.
func TestCSMS(t *testing.T) {
	t.Parallel()

	handler := newHandler(slog.New(slog.DiscardHandler), business{})
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	//nolint:bodyclose,exhaustruct_v5 // No body after an upgrade.
	station, _, err := websocket.Dial(
		t.Context(), server.URL+"/CS001",
		&websocket.DialOptions{Subprotocols: []string{"ocpp1.6"}},
	)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = station.CloseNow() })

	for _, step := range []struct{ call, answer string }{
		{
			`[2,"1","BootNotification",` +
				`{"chargePointVendor":"V","chargePointModel":"M"}]`,
			`[3,"1",{`,
		},
		{
			`[2,"2","StartTransaction",{"connectorId":1,` +
				`"idTag":"T","meterStart":0,` +
				`"timestamp":"2026-12-25T10:00:00Z"}]`,
			`[3,"2",`,
		},
		{
			`[2,"3","StopTransaction",{"transactionId":1,` +
				`"meterStop":9,"timestamp":"2026-12-25T10:00:00Z",` +
				`"note":"x"}]`,
			`[4,"3","FormationViolation"`,
		},
		{
			`[2,"4","StopTransaction",{"transactionId":1,` +
				`"meterStop":9,"timestamp":"2026-12-25T10:00:00Z"}]`,
			`[3,"4",`,
		},
		{
			`[2,"5","DataTransfer",{"vendorId":"V"}]`,
			`[3,"5",{"status":"UnknownVendorId"`,
		},
		{
			`[2,"6","Authorize",{"idTag":"T"}]`,
			`[3,"6",{"idTagInfo":{"status":"Accepted"`,
		},
		{
			`[2,"7","SignCertificate",{"csr":"C"}]`,
			`[3,"7",{"status":"Rejected"`,
		},
	} {
		wantAnswer(t, station, step.call, step.answer)
	}

	err = station.Close(websocket.StatusNormalClosure, "")
	if err != nil {
		t.Error(err)
	}

	// Shutdown waits until the server has ended the session.
	err = handler.Shutdown(t.Context(), int(websocket.StatusGoingAway), "")
	if err != nil {
		t.Error(err)
	}
}
