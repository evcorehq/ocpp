//go:build !unit && !integration

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/evcorehq/ocpp/apiserver"
	"github.com/evcorehq/ocpp/grpcapi/command"
	"github.com/evcorehq/ocpp/link"
	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/ocpp/session"
	"github.com/evcorehq/ocpp16/chargepoint"
	memstore16 "github.com/evcorehq/ocpp16/memstore"
	memstore201 "github.com/evcorehq/ocpp201/memstore"
	"github.com/evcorehq/ocpp21/chargingstation"
	memstore21 "github.com/evcorehq/ocpp21/memstore"
	store21port "github.com/evcorehq/ocpp21/store"
	"github.com/evcorehq/ocpp21j"
	"github.com/evcorehq/ocppcore"
	"github.com/evcorehq/ocppcore/engine"
	"github.com/evcorehq/ocppcore/registry"
	"github.com/evcorehq/ocppsecurity"
)

// The frames of the tests of versionEngine.
const (
	streamSend = `[6,"send-1","NotifyPeriodicEventStream",%s]`
	// refusedHeartbeat has a field that no Heartbeat defines, with a value
	// that must not reach the log.
	refusedHeartbeat = `[2,"m1","Heartbeat",{"vendorNote":"DRIVER-7"}]`
	validHeartbeat   = `[2,"m0","Heartbeat",{}]`
	parseFailed      = "Parse: %v"
	clearCacheCall   = `[2,"clear-1","ClearCache",{}]`
)

// discard is a session.Sender that takes every frame and sends nothing.
type discard struct{}

func (discard) Send(context.Context, session.Connection, []byte) error {
	return nil
}

// bench is a versionEngine without a gateway, with stores in memory. The test
// calls it.
type bench struct {
	versionEngine

	commands commands
	conn     link.Conn
}

// newBench returns the bench of a version. change can change its stores.
func newBench(
	t *testing.T,
	version string,
	record apiserver.Telemetry,
	logger *slog.Logger,
	change func(*engine.Config),
) bench {
	t.Helper()

	stores := engine.Config{
		Stations: new(registry.Memory),
		Store16:  memstore16.New(), Store201: memstore201.New(),
		Store21:   memstore21.New(),
		Decider16: nil, Decider201: nil, Decider21: nil,
	}
	change(&stores)

	rules := func() *engine.Engine { return engine.New(stores) }
	messages := newMessages(record, operator.DefaultSlug, logger)
	runner := session.New(session.Config{
		Engine: rules, Store: new(ocppcore.MemoryStore), Sender: discard{},
		Receive: messages.received, Exchange: nil, Timeout: shortWait, Now: nil,
	})

	return bench{
		versionEngine: versionEngine{
			runner: runner, rules: rules, events: memoryStores21(),
			logger: messages.logger, subprotocol: version,
			allowProfile0: false,
		},
		commands: commands{
			server: nil, record: messages, runner: runner, rules: rules,
			stopping: nil,
		},
		conn: link.Conn{
			StationID: stationID, ConnectionID: connID, GatewayID: gatewayID,
			BootID: nodeBoot, Subprotocol: version,
			PendingProfile: ocppsecurity.ProfileNone,
		},
	}
}

// open starts the session of the station.
func (b bench) open(t *testing.T) bench {
	t.Helper()

	err := b.runner.Open(t.Context(), sessionOf(b.conn))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	return b
}

func keepStores(*engine.Config) {}

func (b bench) frame(t *testing.T, frame string, receivedAt time.Time) {
	t.Helper()

	err := b.Frame(t.Context(), b.conn, link.Frame{
		Data: []byte(frame), ReceivedAt: receivedAt,
	})
	if err != nil {
		t.Errorf("Frame(%s): %v", frame, err)
	}
}

// The core logs a refused CALL once, without its payload, and logs nothing for
// one that it answers.
func TestVersionEngine_LogsRefusals(t *testing.T) {
	t.Parallel()

	for version, code := range map[string]string{
		ocpp16:  "FormationViolation",
		ocpp201: "ProtocolError",
	} {
		t.Run(version, func(t *testing.T) {
			t.Parallel()

			record := newRecording()
			logger := slog.New(slog.NewJSONHandler(record.logs, nil))
			test := newBench(
				t, version, noRecord(), logger, keepStores,
			).open(t)

			test.frame(t, validHeartbeat, time.Now())
			test.frame(t, refusedHeartbeat, time.Now())
			wantRefusalLog(t, record.logs.String(), code)
		})
	}
}

// wantRefusalLog checks the one log line of a refused Heartbeat.
func wantRefusalLog(t *testing.T, logged, code string) {
	t.Helper()

	var line map[string]any

	err := json.Unmarshal([]byte(logged), &line)
	if err != nil {
		t.Fatalf("log %q: %v", logged, err)
	}

	for key, want := range map[string]string{
		"msg": "call refused", "level": "WARN", "station_id": stationID,
		"action": "Heartbeat", "message_id": "m1", "error_code": code,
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

// closedStore16 cannot read a Charge Point.
type closedStore16 struct {
	*memstore16.Store
}

func (closedStore16) ChargePoint(
	context.Context, chargepoint.Identity,
) (chargepoint.ChargePoint, error) {
	return chargepoint.ChargePoint{}, errStoreClosed
}

// A fault of the core is logged as one, and not as a refused CALL. The frame
// got its answer, so the queue does not deliver it again.
func TestVersionEngine_LogsFault(t *testing.T) {
	t.Parallel()

	record := newRecording()
	test := newBench(t, ocpp16, noRecord(), record.logger(),
		func(stores *engine.Config) {
			stores.Store16 = closedStore16{Store: memstore16.New()}
		},
	).open(t)

	test.frame(t, bootCall, time.Now())

	logs := record.logs.String()
	if !strings.Contains(logs, "frame handled with a fault") ||
		!strings.Contains(logs, errStoreClosed.Error()) ||
		strings.Contains(logs, "call refused") {
		t.Errorf("log = %s, want the fault", logs)
	}
}

// OCPP 2.0.1 and 2.1 allow no space in an identity, but OCPP 1.6 does (Part 4,
// section 3.1.1).
func TestVersionEngine_Allows(t *testing.T) {
	t.Parallel()

	for version, want := range map[string]bool{
		ocpp16: true, ocpp201: false, ocpp21: false,
	} {
		test := newBench(t, version, noRecord(), quiet(), keepStores)

		if !test.Allows(stationID) || test.Allows("CS 001") != want {
			t.Errorf("%s: a wrong identity passes, or not a right one", version)
		}
	}
}

// A message with an identity that the version does not allow is dropped.
func TestVersionEngine_IdentityNotAllowed(t *testing.T) {
	t.Parallel()

	record := newRecording()
	test := newBench(t, ocpp21, noRecord(), record.logger(), keepStores)
	test.conn.StationID = "CP:001"

	test.frame(t, validHeartbeat, time.Now())

	err := errors.Join(
		test.Open(t.Context(), test.conn),
		test.Closed(t.Context(), test.conn, link.Closure{
			Reason: "", Code: noMessage,
		}),
	)
	if err != nil {
		t.Errorf("Open, Closed: %v", err)
	}

	if !strings.Contains(record.logs.String(), "identity not allowed") {
		t.Errorf("log = %s, want the identity", record.logs)
	}
}

// closedStore21 cannot read a Charging Station.
type closedStore21 struct {
	store21port.Store
}

func (closedStore21) ChargingStation(
	context.Context, ocpp21j.ChargingStationIdentity,
) (chargingstation.ChargingStation, error) {
	return chargingstation.ChargingStation{}, errStoreClosed
}

// The data of a stream is an event (use case N11). A SEND message that breaks
// the spec is dropped, and a fault of the store is not.
func TestVersionEngine_Send(t *testing.T) {
	t.Parallel()

	const (
		oneEvent = 1
		first    = 0
	)

	record, now := newRecording(), time.Now()
	providers := record.providers()
	providers.Payloads = true

	kept := memstore21.New()
	test := newBench(t, ocpp21, providers, record.logger(),
		func(stores *engine.Config) { stores.Store21 = kept },
	).open(t)

	test.frame(t, fmt.Sprintf(streamSend, streamData21), now)
	test.frame(t, strings.Replace(
		fmt.Sprintf(streamSend, noFields21), "send-1", "send-2", oneEvent,
	), now)
	test.frame(t, `[6,"send-3","Heartbeat",{}]`, now)

	saved := kept.Events()
	if len(saved) != oneEvent || !saved[first].ReceivedAt.Equal(now) {
		t.Errorf("saved %v, want one event at %v", saved, now)
	}

	closed := newBench(t, ocpp21, providers, record.logger(),
		func(stores *engine.Config) {
			stores.Store21 = closedStore21{Store: kept}
		},
	).open(t)

	err := closed.Frame(t.Context(), closed.conn, link.Frame{
		Data:       []byte(fmt.Sprintf(streamSend, streamData21)),
		ReceivedAt: now,
	})
	if !errors.Is(err, errStoreClosed) {
		t.Errorf("closed store: %v, want %v", err, errStoreClosed)
	}

	checkSends(t, record)
}

// The Caller of the Command service gives the errors of the session as the ones
// of the service.
func TestCommands_Errors(t *testing.T) {
	t.Parallel()

	for version, subprotocol := range subprotocols() {
		test := newBench(t, subprotocol, noRecord(), quiet(), keepStores)

		_, offline := test.commands.Call(
			t.Context(), stationID, version, []byte(clearCacheCall),
		)
		opened := test.runner.Open(t.Context(), sessionOf(test.conn))
		_, silent := test.commands.Call(
			t.Context(), stationID, version, []byte(clearCacheCall),
		)

		if !errors.Is(offline, command.ErrNotConnected) || opened != nil ||
			!errors.Is(silent, command.ErrNoAnswer) {
			t.Errorf("%s: offline: %v, Open: %v, no answer: %v",
				subprotocol, offline, opened, silent)
		}
	}
}

// A rule of the spec that stops a command has its own error, and an error that
// the service does not name stays as it is.
func TestCommandError(t *testing.T) {
	t.Parallel()

	for from, want := range map[error]error{
		engine.ErrInvalidCall:      command.ErrInvalidCall,
		engine.ErrNotAccepted:      command.ErrNotAccepted,
		engine.ErrAlreadyAccepted:  command.ErrAlreadyAccepted,
		engine.ErrTooManyPasswords: command.ErrTooManyPasswords,
		registry.ErrUnknownStation: command.ErrNotConnected,
		session.ErrNotSent:         command.ErrNotSent,
		session.ErrInvalidAnswer:   command.ErrInvalidAnswer,
		context.Canceled:           context.Canceled,
		errStoreFault:              errStoreFault,
	} {
		got := commandError(from)
		if !errors.Is(got, want) || !errors.Is(got, from) {
			t.Errorf("commandError(%v) = %v, want %v", from, got, want)
		}
	}
}
