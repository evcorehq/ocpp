//go:build !functional && !integration

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/evcorehq/ocpp16/chargepoint"
	"github.com/evcorehq/ocpp16/decider"
	"github.com/evcorehq/ocpp16/dispatch"
	"github.com/evcorehq/ocpp16/memstore"
	"github.com/evcorehq/ocpp16j"
	decider201 "github.com/evcorehq/ocpp201/decider"
	memstore201 "github.com/evcorehq/ocpp201/memstore"
	"github.com/evcorehq/ocpp201j"
)

const (
	refusedStation = "CP001"
	refusedMessage = "m1"
	// refusedPayload has a field that no Heartbeat defines, with a value that
	// must not reach the log.
	refusedPayload = `{"vendorNote":"DRIVER-7"}`
	validPayload   = `{}`
)

var errCore = errors.New("store away")

// wantRefusalLog checks the one log line of a refused Heartbeat.
func wantRefusalLog(t *testing.T, logged, code string) {
	t.Helper()

	var line map[string]any

	err := json.Unmarshal([]byte(logged), &line)
	if err != nil {
		t.Fatalf("log %q: %v", logged, err)
	}

	for key, want := range map[string]string{
		"msg": "call refused", "level": "WARN", "station_id": refusedStation,
		"action": "Heartbeat", "message_id": refusedMessage, "error_code": code,
	} {
		if line[key] != want {
			t.Errorf("%s = %v, want %s", key, line[key], want)
		}
	}

	if !strings.Contains(logged, "vendorNote") ||
		strings.Contains(logged, "DRIVER-7") {
		t.Errorf("log %s: want the name of the field, not its value", logged)
	}
}

func jsonLogger(output *bytes.Buffer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(output, nil))
}

func call16(t *testing.T, payload string) ocpp16j.Call {
	t.Helper()

	uniqueID, err := ocpp16j.NewUniqueId(refusedMessage)
	if err != nil {
		t.Fatal(err)
	}

	call, err := ocpp16j.NewCall(
		uniqueID, ocpp16j.ActionHeartbeat, json.RawMessage(payload),
	)
	if err != nil {
		t.Fatal(err)
	}

	return call
}

func call201(t *testing.T, payload string) ocpp201j.Call {
	t.Helper()

	messageID, err := ocpp201j.NewMessageId(refusedMessage)
	if err != nil {
		t.Fatal(err)
	}

	call, err := ocpp201j.NewCall(
		messageID, ocpp201j.ActionHeartbeat, json.RawMessage(payload),
	)
	if err != nil {
		t.Fatal(err)
	}

	return call
}

// The core logs a refused CALL of OCPP 1.6 once, without its payload, and logs
// nothing for one that it answers.
func TestLoggingRefusals16(t *testing.T) {
	t.Parallel()

	var logged bytes.Buffer

	handle := record16(portsOf(noRecord(), jsonLogger(&logged))).received16(
		handle16(memstore.New(), none[decider.Decider]))

	for _, payload := range []string{validPayload, refusedPayload} {
		_, err := handle(
			t.Context(), refusedStation, call16(t, payload), time.Now(),
		)
		if err != nil {
			t.Fatal(err)
		}
	}

	wantRefusalLog(t, logged.String(), "FormationViolation")
}

// The caller of the HandleFunc logs a fault of the core, so
// loggingRefusals16 does not.
func TestLoggingRefusals16_CoreFault(t *testing.T) {
	t.Parallel()

	var logged bytes.Buffer

	recorded := record16(portsOf(noRecord(), jsonLogger(&logged)))
	handle := recorded.received16(func(
		ctx context.Context,
		identity chargepoint.Identity,
		call ocpp16j.Call,
		_ time.Time,
	) (ocpp16j.Message, error) {
		reply, err := dispatch.New(dispatch.Config{
			Store: memstore.New(), Decider: nil, Now: nil,
		}).HandleCall(ctx, identity, call)

		return reply, errors.Join(err, errCore)
	})

	_, err := handle(
		t.Context(), refusedStation, call16(t, refusedPayload), time.Now(),
	)
	if !errors.Is(err, errCore) || logged.String() != "" {
		t.Errorf("error %v, log %q; want errCore and no log", err, &logged)
	}
}

func TestLoggingRefusals201(t *testing.T) {
	t.Parallel()

	var logged bytes.Buffer

	handle := record201(portsOf(noRecord(), jsonLogger(&logged))).received201(
		handle201(memstore201.New(), none[decider201.Decider]))

	identity, err := ocpp201j.NewChargingStationIdentity(refusedStation)
	if err != nil {
		t.Fatal(err)
	}

	for _, payload := range []string{validPayload, refusedPayload} {
		_, err = handle(t.Context(), identity, call201(t, payload), time.Now())
		if err != nil {
			t.Fatal(err)
		}
	}

	wantRefusalLog(t, logged.String(), "ProtocolError")
}
