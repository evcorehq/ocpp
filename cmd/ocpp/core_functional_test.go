//go:build !unit && !integration

package main

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/evcorehq/ocpp-gateway/queue"
	"github.com/evcorehq/ocpp-gateway/queue/memory"
	"github.com/evcorehq/ocpp/apiserver"
	"github.com/evcorehq/ocpp/grpc16/command"
	"github.com/evcorehq/ocpp/link"
	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/ocpp/registry"
	"github.com/evcorehq/ocpp/session16"
	"github.com/evcorehq/ocpp/settings"
	domain "github.com/evcorehq/ocpp16/events"
	"github.com/evcorehq/ocpp16/memstore"
	"github.com/evcorehq/ocpp16j"
	adminpb "github.com/evcorehq/ocppapi/admin"
	"github.com/evcorehq/ocppapi/gateway"
	commandpb "github.com/evcorehq/ocppapi/ocpp16/command"
	datapb "github.com/evcorehq/ocppapi/ocpp16/data"
	eventspb "github.com/evcorehq/ocppapi/ocpp16/events"
	"github.com/evcorehq/ocppcore"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

const (
	gatewayID   = "gateway-1"
	stationID   = "CP001"
	connID      = "0190a5c8-0000-7000-8000-000000000001"
	ocpp16      = "ocpp1.6"
	loopback    = "127.0.0.1:0"
	waitTimeout = 5 * time.Second
	shortWait   = 50 * time.Millisecond
	noProfile   = 0
	basicAuth   = 1
	oneAnswer   = 1
	noMessage   = 0
	stopRounds  = 20
)

// Frames of the Charge Point, in the layout of OCPP-J 1.6 section 4.2.1,
// with the Payloads of OCPP 1.6 sections 4.2 and 4.6.
const (
	bootCall = `[2,"boot-1","BootNotification",` +
		`{"chargePointVendor":"VendorX","chargePointModel":"SingleSocket"}]`
	heartbeatCall = `[2,"hb-1","Heartbeat",{}]`
	malformed     = `not OCPP-J`
	resetAccepted = `{"status":"Accepted"}`
)

// fixture runs a composed core on the in-memory queue, with the Command
// service on a loopback port, and plays the gateway node.
type fixture struct {
	gateway *memory.Gateway
	command commandpb.CommandServiceClient
	admin   adminpb.AdministrationServiceClient
	data    datapb.DataServiceClient
	address string
	// conn is the gRPC connection to the core.
	conn *grpc.ClientConn
	// offered lists the subprotocols that the station offers, and version is
	// the one it expects to get.
	offered []string
	version string
}

// memoryStore16 keeps the OCPP 1.6 state and events in memory.
type memoryStore16 struct {
	*memstore.Store
}

func (memoryStore16) SaveConnectionEvent(
	context.Context, string, domain.Record,
) error {
	return nil
}

// After gives no event: the tests of package postgres cover the log.
func (memoryStore16) After(
	context.Context, string, int,
) ([]*eventspb.Event, error) {
	return nil, nil
}

// newMemoryCore composes a core whose stores live in memory, and which records
// nothing.
func newMemoryCore(end queue.Core) *core {
	return newCore(memoryConfig(end))
}

// memoryConfig returns the config of a core whose stores live in memory.
func memoryConfig(end queue.Core) coreConfig {
	return coreConfig{
		Queue:     end,
		Operators: operator.NewMemory(),
		OnNode: func(context.Context, string) ([]string, error) {
			return []string{queue.DefaultOperator}, nil
		},
		Stores: memoryStores,
		Dial:   noDecider,
		Logger: quiet(),
		Record: noRecord(),
	}
}

// memoryStores returns new stores in memory.
func memoryStores(string) stores {
	store := memoryStore16{Store: memstore.New()}

	return stores{
		Stations: new(registry.Memory),
		Routes:   new(link.MemoryRoutes),
		Sessions: new(ocppcore.MemoryStore),
		OCPP16:   stores16{Store: store, Events: store},
		OCPP201:  memoryStores201(),
		OCPP21:   memoryStores21(),
	}
}

// noDecider is the dialFunc of a core without a CSMS.
func noDecider(string) (deciders, func() error, error) {
	return dialDecider("")
}

// registerDefault adds the API services of the default operator to server,
// without a token.
func registerDefault(t *testing.T, composed *core, server *grpc.Server) {
	t.Helper()

	_, err := composed.services(t.Context())
	if err != nil {
		t.Fatalf("services: %v", err)
	}

	composed.operators.cores[operator.DefaultID].
		register(server, composed.stopped)
	healthpb.RegisterHealthServer(server, composed.health)
}

func newFixture(t *testing.T) fixture {
	t.Helper()

	return newRecordedFixture(t, noRecord(), quiet())
}

// newRecordedFixture is newFixture for a core that records to record and
// logger.
func newRecordedFixture(
	t *testing.T, record apiserver.Telemetry, logger *slog.Logger,
) fixture {
	t.Helper()

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	broker := memory.NewBroker()

	node, err := broker.Gateway(gatewayID)
	if err != nil {
		t.Fatalf("Gateway: %v", err)
	}

	config := memoryConfig(broker.Core())
	config.Record, config.Logger = record, logger
	composed := newCore(config)

	listener, err := new(net.ListenConfig).Listen(ctx, "tcp", loopback)
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}

	server := grpc.NewServer()
	registerDefault(t, composed, server)

	go func() { _ = server.Serve(listener) }()

	t.Cleanup(server.Stop)

	go func() { _ = composed.serve(ctx) }()

	conn, err := grpc.NewClient(
		listener.Addr().String(),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	return fixture{
		gateway: node,
		command: commandpb.NewCommandServiceClient(conn),
		admin:   adminpb.NewAdministrationServiceClient(conn),
		data:    datapb.NewDataServiceClient(conn),
		address: listener.Addr().String(),
		conn:    conn,
		offered: []string{ocpp16},
		version: ocpp16,
	}
}

// create adds the station on the given security profile, and returns the
// password that the core made for it.
func (fix fixture) create(t *testing.T, profile int32) string {
	t.Helper()

	created, err := fix.admin.CreateStation(
		context.Background(),
		&adminpb.CreateStationRequest{
			StationId:          stationID,
			SecurityProfile:    profile,
			AuthorizationKey:   nil,
			CertificateSubject: nil,
			BasicAuthPassword:  nil,
		},
	)
	if err != nil {
		t.Fatalf("CreateStation: %v", err)
	}

	return created.GetAuthorizationKey()
}

func (fix fixture) envelope() *gateway.GatewayMessage {
	return &gateway.GatewayMessage{
		OperatorSlug: "",
		Traceparent:  "",
		StationId:    stationID,
		ConnectionId: connID,
		GatewayId:    gatewayID,
		Subprotocol:  fix.version,
		Body:         nil,
	}
}

// publish sends msg from the gateway node to the core.
func (fix fixture) publish(t *testing.T, msg *gateway.GatewayMessage) {
	t.Helper()

	body, err := proto.Marshal(msg)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	err = fix.gateway.Publish(context.Background(), queue.Message{
		StationID: queue.StationID(msg.GetOperatorSlug(), stationID),
		Node:      gatewayID,
		Body:      body,
	})
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
}

// connect creates the station without security and opens its connection.
func (fix fixture) connect(t *testing.T) {
	t.Helper()
	fix.create(t, noProfile)

	got := fix.dial(t, "")
	if got.GetAccepted().GetSubprotocol() != fix.version {
		t.Fatalf("ConnectResult %v, want accepted with %s", got, fix.version)
	}
}

// dial asks for a connection with an Authorization header, and returns the
// answer of the core.
func (fix fixture) dial(
	t *testing.T,
	authorization string,
) *gateway.ConnectResult {
	t.Helper()

	msg := fix.envelope()
	msg.Subprotocol = ""
	msg.Body = &gateway.GatewayMessage_Connect{
		Connect: &gateway.Connect{ //nolint:exhaustruct_v5 // deprecated field
			Subprotocols:       fix.offered,
			Tls:                false,
			ClientCertificates: nil,
			Authorization:      authorization,
		},
	}
	fix.publish(t, msg)

	return fix.receive(t).GetConnectResult()
}

func (fix fixture) frame(t *testing.T, data string) {
	t.Helper()

	msg := fix.envelope()
	msg.Body = &gateway.GatewayMessage_Frame{
		Frame: &gateway.Frame{Data: []byte(data), ReceivedAt: nil},
	}
	fix.publish(t, msg)
}

// receive takes the next message of the core to the gateway node.
func (fix fixture) receive(t *testing.T) *gateway.CoreMessage {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), waitTimeout)
	defer cancel()

	delivery, err := fix.gateway.Receive(ctx)
	if err != nil {
		t.Fatalf("Receive: %v", err)
	}

	msg := new(gateway.CoreMessage)

	err = proto.Unmarshal(delivery.Message().Body, msg)
	if err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	err = delivery.Ack(ctx)
	if err != nil {
		t.Fatalf("Ack: %v", err)
	}

	return msg
}

// sent returns the frame of the next Send of the core.
func (fix fixture) sent(t *testing.T) string {
	t.Helper()

	msg := fix.receive(t)
	if msg.GetSend() == nil {
		t.Fatalf("got %v, want a Send", msg)
	}

	return string(msg.GetSend().GetData())
}

// The core accepts a station on ocpp1.6 and answers its BootNotification
// through the gateway (OCPP 1.6 section 4.2).
func TestCore_AnswersBootNotification(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.connect(t)
	fix.frame(t, bootCall)

	got := fix.sent(t)
	if !strings.HasPrefix(got, bootAnswered) {
		t.Errorf("sent %s, want the CALLRESULT of boot-1", got)
	}
}

// Without a CSMS nobody can get a certificate signed, so the core answers
// Rejected to a SignCertificate.req (OCPP 1.6 Security Whitepaper,
// A02.FR.12).
func TestCore_RejectsSignCertificate(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.connect(t)
	fix.frame(t, `[2,"sign-1","SignCertificate",{"csr":"PEM"}]`)

	want := `[3,"sign-1",{"status":"Rejected"}]`
	if got := fix.sent(t); got != want {
		t.Errorf("sent %s, want %s", got, want)
	}
}

// The Data API gives what the station reported.
func TestCore_ServesData(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.connect(t)
	fix.frame(t, bootCall)
	fix.sent(t)

	answer, err := fix.data.GetChargePoint(
		t.Context(), &datapb.GetChargePointRequest{StationId: stationID},
	)
	if err != nil {
		t.Fatalf("GetChargePoint: %v", err)
	}

	const want = "VendorX"

	boot := answer.GetChargePoint().GetBootNotification()
	if got := boot.GetChargePointVendor(); got != want {
		t.Errorf("chargePointVendor = %q, want %q", got, want)
	}
}

// A frame that is not OCPP-J is dropped; the next CALL still gets its
// answer.
func TestCore_DropsMalformedFrame(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.connect(t)
	fix.frame(t, malformed)
	fix.frame(t, heartbeatCall)

	got := fix.sent(t)
	if !strings.HasPrefix(got, `[3,"hb-1",{"currentTime":`) {
		t.Errorf("sent %s, want the Heartbeat answer", got)
	}
}

// A Reset of the Command service goes to the station as a CALL, and its
// CALLRESULT comes back as the answer (OCPP 1.6 section 5.14).
func TestCore_CommandReachesStation(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.connect(t)

	type result struct {
		answer *commandpb.ResetResponse
		err    error
	}

	results := make(chan result, oneAnswer)

	go func() {
		answer, err := fix.command.Reset(
			context.Background(),
			&commandpb.ResetRequest{
				StationId: stationID,
				Type:      commandpb.ResetType_RESET_TYPE_HARD,
			},
		)
		results <- result{answer: answer, err: err}
	}()

	parsed, err := ocpp16j.Parse([]byte(fix.sent(t)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	call, ok := parsed.(ocpp16j.Call)
	if !ok || call.Action() != ocpp16j.ActionReset {
		t.Fatalf("sent %v, want a Reset CALL", parsed)
	}

	reply, err := ocpp16j.NewCallResult(
		call.UniqueId(), json.RawMessage(resetAccepted),
	)
	if err != nil {
		t.Fatalf("NewCallResult: %v", err)
	}

	data, err := reply.MarshalJSON()
	if err != nil {
		t.Fatalf("MarshalJSON: %v", err)
	}

	fix.frame(t, string(data))

	got := <-results
	if got.err != nil ||
		got.answer.GetStatus() != commandpb.ResetStatus_RESET_STATUS_ACCEPTED {
		t.Errorf("Reset: %v, %v; want Accepted", got.answer, got.err)
	}
}

// The Command service refuses a charging profile that breaks a rule of the
// Central System: a TxProfile needs a transaction on a connector (OCPP 1.6
// section 5.16). It answers before it looks for the station.
func TestCore_RefusesChargingProfile(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)

	const profile = `{"stationId":"CP001","csChargingProfiles":{` +
		`"chargingProfilePurpose":"CHARGING_PROFILE_PURPOSE_TYPE_TX_PROFILE",` +
		`"chargingProfileKind":"CHARGING_PROFILE_KIND_TYPE_RELATIVE",` +
		`"chargingSchedule":{"chargingRateUnit":"CHARGING_RATE_UNIT_TYPE_A",` +
		`"chargingSchedulePeriod":[{"limit":"16"}]}}}`

	request := new(commandpb.SetChargingProfileRequest)

	err := protojson.Unmarshal([]byte(profile), request)
	if err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), waitTimeout)
	defer cancel()

	_, err = fix.command.SetChargingProfile(ctx, request)
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("SetChargingProfile: %v, want InvalidArgument", err)
	}
}

// A command to a station without an open connection fails at once with
// Unavailable; nothing waits for later.
func TestCore_CommandToOfflineStation(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)

	ctx, cancel := context.WithTimeout(context.Background(), waitTimeout)
	defer cancel()

	_, err := fix.command.Reset(ctx, &commandpb.ResetRequest{
		StationId: stationID,
		Type:      commandpb.ResetType_RESET_TYPE_SOFT,
	})
	if status.Code(err) != codes.Unavailable {
		t.Errorf("Reset: %v, want Unavailable", err)
	}

	backlog, err := fix.gateway.Backlog(ctx, stationID)
	if err != nil {
		t.Fatalf("Backlog: %v", err)
	}

	if backlog.Messages != noMessage {
		t.Errorf("backlog %v, want nothing kept for the station", backlog)
	}
}

// basic returns the Authorization header of the station with the password
// that the hexadecimal key stands for.
func basic(t *testing.T, key string) string {
	t.Helper()

	password, err := hex.DecodeString(key)
	if err != nil {
		t.Fatalf("key: %v", err)
	}

	return "Basic " + base64.StdEncoding.EncodeToString(
		append([]byte(stationID+":"), password...),
	)
}

func wantRefused(t *testing.T, got *gateway.ConnectResult, want int) {
	t.Helper()

	if int(got.GetRefused().GetHttpStatus()) != want {
		t.Errorf("ConnectResult %v, want refused with %d", got, want)
	}
}

// changePassword sends the station another AuthorizationKey. The station
// answers with the given status.
func (fix fixture) changePassword(t *testing.T, key, answer string) {
	t.Helper()

	results := make(chan error, oneAnswer)

	go func() {
		_, err := fix.command.ChangeConfiguration(
			context.Background(),
			&commandpb.ChangeConfigurationRequest{
				StationId: stationID, Key: "AuthorizationKey", Value: key,
			},
		)
		results <- err
	}()

	parsed, err := ocpp16j.Parse([]byte(fix.sent(t)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	call, ok := parsed.(ocpp16j.Call)
	if !ok {
		t.Fatalf("sent %v, want a CALL", parsed)
	}

	fix.frame(t, `[3,"`+call.UniqueId().String()+`",{"status":"`+
		answer+`"}]`)

	err = <-results
	if err != nil {
		t.Fatalf("ChangeConfiguration: %v", err)
	}
}

// A station that nobody created is refused, and a station on security
// profile 1 needs its password (Security Whitepaper, A00.FR.207).
func TestCore_ChecksCredentials(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	wantRefused(t, fix.dial(t, ""), http.StatusNotFound)

	key := fix.create(t, basicAuth)
	wantRefused(t, fix.dial(t, ""), http.StatusUnauthorized)

	got := fix.dial(t, basic(t, key))
	if got.GetAccepted() == nil {
		t.Errorf("ConnectResult %v, want accepted", got)
	}
}

// The station that accepts a new AuthorizationKey connects with it, and no
// longer with the old one (Security Whitepaper, A01.FR.03). One that rejects
// it keeps the old one (A01.FR.04).
func TestCore_ChangesPassword(t *testing.T) {
	t.Parallel()

	const (
		refusedKey = "30313233343536373839414243444546"
		newKey     = "46454443424139383736353433323130"
	)

	fix := newFixture(t)
	oldKey := fix.create(t, basicAuth)
	fix.dial(t, basic(t, oldKey))

	fix.changePassword(t, refusedKey, "Rejected")
	fix.changePassword(t, newKey, "Accepted")

	wantRefused(t, fix.dial(t, basic(t, oldKey)), http.StatusUnauthorized)
	wantRefused(t, fix.dial(t, basic(t, refusedKey)), http.StatusUnauthorized)

	got := fix.dial(t, basic(t, newKey))
	if got.GetAccepted() == nil {
		t.Errorf("ConnectResult %v, want accepted with the new key", got)
	}
}

// A password that the spec does not allow is not sent to the station.
func TestCore_RefusesInvalidPassword(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.connect(t)

	_, err := fix.command.ChangeConfiguration(
		context.Background(),
		&commandpb.ChangeConfigurationRequest{
			StationId: stationID, Key: "AuthorizationKey", Value: "short",
		},
	)
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("ChangeConfiguration: %v, want InvalidArgument", err)
	}
}

// A station without a certificate subject could not connect with security
// profile 3, so the change is not sent.
func TestCore_RefusesProfileWithoutSubject(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.connect(t)

	_, err := fix.command.ChangeConfiguration(
		context.Background(),
		&commandpb.ChangeConfigurationRequest{
			StationId: stationID, Key: "SecurityProfile", Value: "3",
		},
	)
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("ChangeConfiguration: %v, want InvalidArgument", err)
	}
}

// A station that is deleted loses its connection and cannot come back.
func TestCore_DeletesStation(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.connect(t)

	_, err := fix.admin.DeleteStation(
		context.Background(),
		&adminpb.DeleteStationRequest{StationId: stationID},
	)
	if err != nil {
		t.Fatalf("DeleteStation: %v", err)
	}

	got := fix.receive(t)
	if got.GetClose() == nil {
		t.Errorf("got %v, want a Close", got)
	}

	wantRefused(t, fix.dial(t, ""), http.StatusNotFound)
}

// The health check of a running core passes.
func TestHealthcheck_Serving(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)

	deadline := time.Now().Add(waitTimeout)

	for {
		err := healthcheck(context.Background(), lookupEnv(map[string]string{
			"OCPP_API_LISTEN_ADDRESS": fix.address,
		}))
		if err == nil {
			return
		}

		if time.Now().After(deadline) {
			t.Fatalf("healthcheck: %v", err)
		}

		time.Sleep(shortWait)
	}
}

// A core whose context ends at once stops without an error, even when
// the API server is stopped before it starts to serve.
func TestServe_StopsAtOnce(t *testing.T) {
	t.Parallel()

	for range stopRounds {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		composed := newMemoryCore(memory.NewBroker().Core())

		err := serve(ctx, composed, settings.Core{
			DatabaseURL:       "",
			QueueURL:          "",
			APIListenAddress:  loopback,
			APIToken:          "",
			APITLSCertFile:    "",
			APITLSKeyFile:     "",
			DeciderAddress:    "",
			TelemetryEndpoint: nil,
			TelemetryPayloads: false,
			LogLevel:          slog.LevelInfo,
		}, slog.New(slog.DiscardHandler))
		if err != nil {
			t.Fatalf("serve: %v", err)
		}
	}
}

// discardSender takes every frame and sends nothing.
type discardSender struct{}

func (discardSender) Send(context.Context, session16.Connection, []byte) error {
	return nil
}

// The Caller of the Command service maps the session's errors to the
// service's: ErrOffline to ErrNotConnected, ErrNoAnswer to ErrNoAnswer.
func TestCaller16_Errors(t *testing.T) {
	t.Parallel()

	runner := session16.New(session16.Config{
		Store:    new(ocppcore.MemoryStore),
		Sender:   discardSender{},
		Handle:   nil,
		Answered: nil,
		Lock:     nil,
		Timeout:  shortWait,
		Now:      nil,
	})
	caller := caller16{
		sender: runner, record: record16(portsOf(noRecord(), quiet())),
	}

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

	_, err = caller.Call(context.Background(), stationID, call)
	if !errors.Is(err, command.ErrNotConnected) {
		t.Errorf("offline: %v, want %v", err, command.ErrNotConnected)
	}

	err = runner.Open(context.Background(), session16.Connection{
		Identity: stationID, ConnectionId: connID,
	})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	_, err = caller.Call(context.Background(), stationID, call)
	if !errors.Is(err, command.ErrNoAnswer) {
		t.Errorf("no answer: %v, want %v", err, command.ErrNoAnswer)
	}
}

// lookupEnv returns a lookup function over values, in place of
// os.LookupEnv.
func lookupEnv(values map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		value, ok := values[key]

		return value, ok
	}
}

// The core and its health check report a TLS file that they cannot read.
func TestServe_TLSFileMissing(t *testing.T) {
	t.Parallel()

	missing := filepath.Join(t.TempDir(), "missing.pem")

	config := new(settings.Core)
	config.APIListenAddress = loopback
	config.APITLSCertFile = missing
	config.APITLSKeyFile = missing

	err := serve(
		t.Context(), newMemoryCore(memory.NewBroker().Core()), *config,
		slog.New(slog.DiscardHandler),
	)
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("serve: %v, want os.ErrNotExist", err)
	}

	err = healthcheck(t.Context(), lookupEnv(map[string]string{
		envAPICertFile: missing,
	}))
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("healthcheck: %v, want os.ErrNotExist", err)
	}
}
