//go:build !unit && !integration

package main

import (
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/coder/websocket"
)

// ended is the rest of a TransactionEvent that ends the transaction.
const ended = `"eventType":"Ended",` +
	`"timestamp":"2026-12-25T10:00:00Z",` +
	`"triggerReason":"StopAuthorized","seqNo":1,` +
	`"transactionInfo":{"transactionId":"T1"}}]`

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

// step is a CALL of the Charging Station and the start of its answer.
type step struct{ call, answer string }

// steps returns the messages of one visit of an EV.
func steps() []step {
	return []step{
		{
			`[2,"1","BootNotification",{"reason":"PowerUp",` +
				`"chargingStation":{"model":"M","vendorName":"V",` +
				`"serialNumber":"S-1"}}]`,
			`[3,"1",{`,
		},
		{
			`[2,"2","TransactionEvent",{"eventType":"Started",` +
				`"timestamp":"2026-12-25T10:00:00Z",` +
				`"triggerReason":"Authorized","seqNo":0,` +
				`"transactionInfo":{"transactionId":"T1"},` +
				`"evse":{"id":1,"connectorId":1},` +
				`"idToken":{"idToken":"AA","type":"Central"}}]`,
			`[3,"2",{"idTokenInfo":{"status":"Accepted"`,
		},
		{
			`[2,"3","TransactionEvent",{"note":"x",` + ended,
			`[4,"3",`,
		},
		{
			`[2,"4","TransactionEvent",{` + ended,
			`[3,"4",{}]`,
		},
		{
			`[2,"5","DataTransfer",{"vendorId":"V"}]`,
			`[3,"5",{"status":"UnknownVendorId"`,
		},
		{
			`[2,"6","Authorize",{"idToken":{"idToken":"AA",` +
				`"type":"Central"}}]`,
			`[3,"6",{"idTokenInfo":{"status":"Accepted"`,
		},
		{
			`[2,"7","SignCertificate",{"csr":"C"}]`,
			`[3,"7",{"status":"Rejected"`,
		},
		{
			`[2,"8","NotifyEVChargingNeeds",{"evseId":1,"chargingNeeds":` +
				`{"requestedEnergyTransfer":"DC"}}]`,
			`[3,"8",{"status":"Rejected"`,
		},
		{
			`[2,"9","NotifyEVChargingSchedule",{"evseId":1,` +
				`"timeBase":"2026-12-25T10:00:00Z","chargingSchedule":` +
				`{"id":1,"chargingRateUnit":"W",` +
				`"chargingSchedulePeriod":[{"startPeriod":0,"limit":1}]}}]`,
			`[3,"9",{"status":"Accepted"`,
		},
		{
			`[2,"10","GetCertificateStatus",{"ocspRequestData":` +
				`{"hashAlgorithm":"SHA256","issuerNameHash":"a",` +
				`"issuerKeyHash":"b","serialNumber":"1",` +
				`"responderURL":"http://o"}}]`,
			`[3,"10",{"status":"Failed"`,
		},
		{
			`[2,"11","Get15118EVCertificate",{"action":"Install",` +
				`"iso15118SchemaVersion":"urn:x","exiRequest":"AA=="}]`,
			`[3,"11",{"status":"Failed","exiResponse":""`,
		},
	}
}

// plugAndCharge returns two Authorize messages with a contract certificate: the
// certificate itself, and its hash data.
func plugAndCharge() []step {
	return []step{
		{
			`[2,"12","Authorize",{"idToken":{"idToken":"DE8ACC12E46L89",` +
				`"type":"eMAID"},"certificate":"PEM"}]`,
			`[3,"12",{"certificateStatus":"CertChainError",` +
				`"idTokenInfo":{"status":"Invalid"}`,
		},
		{
			`[2,"13","Authorize",{"idToken":{"idToken":"DE8ACC12E46L89",` +
				`"type":"eMAID"},"iso15118CertificateHashData":` +
				`[{"hashAlgorithm":"SHA256","issuerNameHash":"a",` +
				`"issuerKeyHash":"b","serialNumber":"1",` +
				`"responderURL":"http://o"}]}]`,
			`[3,"13",{"certificateStatus":"CertChainError",` +
				`"idTokenInfo":{"status":"Invalid"}`,
		},
	}
}

// A Charging Station boots, charges once and gets an answer to each
// message. The engine refuses the field "note", which OCPP 2.0.1 does not
// define, and goes on.
func TestCSMS(t *testing.T) {
	t.Parallel()

	handler := newHandler(slog.New(slog.DiscardHandler), business{})
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	//nolint:bodyclose,exhaustruct_v5 // No body after an upgrade.
	station, _, err := websocket.Dial(
		t.Context(), server.URL+"/CS001",
		&websocket.DialOptions{Subprotocols: []string{"ocpp2.0.1"}},
	)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = station.CloseNow() })

	for _, step := range append(steps(), plugAndCharge()...) {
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
