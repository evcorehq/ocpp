//go:build !unit && !functional

package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/evcorehq/ocpp16j"
	"github.com/evcorehq/ocppapi/gateway"
	"github.com/evcorehq/testkit/testdb"
)

// callWait bounds the wait for an answer that never comes.
const callWait = 500 * time.Millisecond

// A core that starts on the database of another one knows the station's
// connection and session. It sends a command at once, before the station
// sends a frame.
func TestCore_RestartKeepsConnection(t *testing.T) {
	t.Parallel()

	const (
		restartStation    = "CP001"
		restartConnection = "0190a5c8-0000-7000-8000-000000000001"
		restartVersion    = "ocpp1.6"
	)

	ctx := t.Context()
	database := testdb.Pool(t)
	logger := slog.New(slog.DiscardHandler)

	err := migrateAll(ctx, database)
	if err != nil {
		t.Fatalf("migrateAll: %v", err)
	}

	before := newDatabaseCore(database, nil, logger)

	err = before.link.Handle(ctx, &gateway.GatewayMessage{
		StationId:    restartStation,
		ConnectionId: restartConnection,
		GatewayId:    "gateway-1",
		Subprotocol:  "",
		Body: &gateway.GatewayMessage_Connect{
			//nolint:exhaustruct_v5 // deprecated field
			Connect: &gateway.Connect{
				Subprotocols:       []string{restartVersion},
				Tls:                false,
				ClientCertificates: nil,
				Authorization:      "",
			},
		},
	})
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}

	after := newDatabaseCore(database, nil, logger)

	route, err := after.link.Route(ctx, restartStation)
	if err != nil || route.ConnectionID != restartConnection {
		t.Fatalf("Route = %+v, %v; want connection %s",
			route, err, restartConnection)
	}

	// Nobody answers here, so the wait ends with the context. An unknown
	// session would fail at once as offline.
	waitCtx, cancel := context.WithTimeout(ctx, callWait)
	defer cancel()

	_, err = after.runner.Call(waitCtx, restartStation, resetCall(t))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Call: %v, want a CALL that waits for its answer", err)
	}
}

func resetCall(t *testing.T) ocpp16j.Call {
	t.Helper()

	uniqueId, err := ocpp16j.NewUniqueId("reset-1")
	if err != nil {
		t.Fatalf("NewUniqueId: %v", err)
	}

	call, err := ocpp16j.NewCall(
		uniqueId, ocpp16j.ActionReset, json.RawMessage(`{"type":"Hard"}`),
	)
	if err != nil {
		t.Fatalf("NewCall: %v", err)
	}

	return call
}
