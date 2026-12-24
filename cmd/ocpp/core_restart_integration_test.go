//go:build !unit && !functional

package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/evcorehq/ocpp/postgres"
	"github.com/evcorehq/ocpp16/chargepoint"
	"github.com/evcorehq/ocpp16/decider"
	"github.com/evcorehq/ocpp16j"
	"github.com/evcorehq/ocpp16messages/starttransaction"
	types "github.com/evcorehq/ocpp16types"
	"github.com/evcorehq/ocppapi/gateway"
	"github.com/evcorehq/testkit/testdb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	restartStation    = "CP001"
	restartConnection = "0190a5c8-0000-7000-8000-000000000001"
	restartVersion    = "ocpp1.6"
)

// callWait bounds the wait for an answer that never comes.
const callWait = 500 * time.Millisecond

// A core that starts on the database of another one knows the station's
// connection and session. It sends a command at once, before the station
// sends a frame.
func TestCore_RestartKeepsConnection(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	database := testdb.Pool(t)
	logger := slog.New(slog.DiscardHandler)

	err := migrateAll(ctx, database)
	if err != nil {
		t.Fatalf("migrateAll: %v", err)
	}

	before := newDatabaseCore(database, nil, logger)

	connect(t, before)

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

// handle passes a message of the station's open connection to composed.
func handle(t *testing.T, composed *core, message *gateway.GatewayMessage) {
	t.Helper()

	message.StationId = restartStation
	message.ConnectionId = restartConnection
	message.GatewayId = "gateway-1"

	err := composed.link.Handle(t.Context(), message)
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
}

func connect(t *testing.T, composed *core) {
	t.Helper()

	//nolint:exhaustruct_v5 // handle sets the other fields
	handle(t, composed, &gateway.GatewayMessage{
		Body: &gateway.GatewayMessage_Connect{
			Connect: &gateway.Connect{
				Subprotocols: []string{restartVersion},
			},
		},
	})
}

func frame(t *testing.T, composed *core, text string) {
	t.Helper()

	//nolint:exhaustruct_v5 // handle sets the other fields
	handle(t, composed, &gateway.GatewayMessage{
		Subprotocol: restartVersion,
		Body: &gateway.GatewayMessage_Frame{
			Frame: &gateway.Frame{
				Data:       []byte(text),
				ReceivedAt: timestamppb.Now(),
			},
		},
	})
}

// acceptStart is a CSMS that accepts every StartTransaction.req.
type acceptStart struct {
	decider.Decider
}

func (acceptStart) StartTransaction(
	context.Context, chargepoint.Identity, starttransaction.Req,
) (types.IdTagInfo, error) {
	return types.NewIdTagInfo(types.IdTagInfoFields{
		ExpiryDate:  nil,
		ParentIdTag: nil,
		Status:      types.AuthorizationStatusAccepted,
	})
}

// A transaction that one core started stops on the next core.
func TestCore_RestartKeepsTransaction(t *testing.T) {
	t.Parallel()

	const (
		firstId = 1
		start   = `[2,"start-1","StartTransaction",{"connectorId":1,` +
			`"idTag":"TAG1","meterStart":0,` +
			`"timestamp":"2026-12-21T10:00:00Z"}]`
		stop = `[2,"stop-1","StopTransaction",{"transactionId":1,` +
			`"meterStop":10,"timestamp":"2026-12-21T10:05:00Z"}]`
	)

	ctx := t.Context()
	database := testdb.Pool(t)
	logger := slog.New(slog.DiscardHandler)
	csms := acceptStart{Decider: nil}

	err := migrateAll(ctx, database)
	if err != nil {
		t.Fatalf("migrateAll: %v", err)
	}

	before := newDatabaseCore(database, csms, logger)
	connect(t, before)
	frame(t, before, start)

	after := newDatabaseCore(database, csms, logger)
	frame(t, after, stop)

	transactionId, err := types.NewInteger(firstId)
	if err != nil {
		t.Fatalf("NewInteger: %v", err)
	}

	saved, err := postgres.NewStore16(database).Transaction(
		ctx, restartStation, transactionId,
	)
	if err != nil {
		t.Fatalf("Transaction: %v", err)
	}

	if _, stopped := saved.StopRequest(); !stopped {
		t.Errorf("Transaction = %+v, want it stopped", saved)
	}
}
