//go:build !unit && !integration

package session_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/evcorehq/ocpp/session"
	memstore16 "github.com/evcorehq/ocpp16/memstore"
	memstore21 "github.com/evcorehq/ocpp21/memstore"
	"github.com/evcorehq/ocppcore"
	"github.com/evcorehq/ocppcore/engine"
	"github.com/evcorehq/ocppcore/registry"
)

const (
	station   = "CP001"
	firstConn = "conn-1"
	newerConn = "conn-2"
	shortWait = 50 * time.Millisecond
	longWait  = 5 * time.Second
	oneFrame  = 1

	heartbeat = `[2,"19223201","Heartbeat",{}]`
	// answered is the start of the CALLRESULT to heartbeat.
	answered     = `[3,"19223201",{"currentTime":`
	malformed    = `[2,"19223201","Heartbeat"]`
	clearCall    = `[2,"clear-1","ClearCache",{}]`
	clearResult  = `[3,"clear-1",{"status":"Accepted"}]`
	unlockCall   = `[2,"unlock-1","UnlockConnector",{"connectorId":1}]`
	unlockResult = `[3,"unlock-1",{"status":"Unlocked"}]`
	clearID      = "clear-1"
	// bootAnswer is the start of the CALLRESULT to a boot.
	bootAnswer = `[3,"b",`
	bootCall   = `[2,"b","BootNotification",{"reason":"PowerUp",` +
		`"chargingStation":{"model":"M","vendorName":"V"}}]`
)

var (
	errBroken = errors.New("broken")
	// receivedAt is the time of receipt of the frames.
	receivedAt = time.Date( //nolint:gochecknoglobals // a constant
		2013, time.February, 1, 20, 53, 32, 0, time.UTC,
	)
)

// sentFrames records the frames that the Runner writes, or fails with err.
type sentFrames struct {
	err error
	// after runs after each frame, and Send returns its error.
	after  func() error
	frames []string
	mu     sync.Mutex
}

func (s *sentFrames) Send(
	_ context.Context, _ session.Connection, frame []byte,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.err != nil {
		return s.err
	}

	s.frames = append(s.frames, string(frame))

	if s.after != nil {
		return s.after()
	}

	return nil
}

func (s *sentFrames) fail(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.err = err
}

func (s *sentFrames) all() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.frames)
}

// want checks the start of each frame that was sent. It waits for them.
func (s *sentFrames) want(t *testing.T, starts ...string) {
	t.Helper()

	for end := time.Now().Add(longWait); len(s.all()) < len(starts) &&
		time.Now().Before(end); {
		time.Sleep(time.Millisecond)
	}

	if got := s.all(); !slices.EqualFunc(got, starts, strings.HasPrefix) {
		t.Fatalf("sent %q, want %q", got, starts)
	}
}

// faultyStore is a store in memory that fails on demand.
type faultyStore struct {
	ocppcore.MemoryStore

	// saves is the number of saves that work before each one fails. Below
	// zero, all work.
	saves int
	// before runs before the next save.
	before func()
	mu     sync.Mutex
}

const (
	openFailed = "Open: %v"
	// defaultTimeout leaves the timeout of a CALL to the Runner.
	defaultTimeout = 0
	wantFault      = "error = %v, want %v"
	allSaves       = -1
	noSaves        = 0
	// twice is how often a test does what must work once.
	twice = 2
)

func (s *faultyStore) Save(
	ctx context.Context,
	current ocppcore.Session,
	taken ...ocppcore.MessageKey,
) (ocppcore.Session, error) {
	s.mu.Lock()
	before := s.before
	s.before = nil
	s.mu.Unlock()

	if before != nil {
		before()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.saves == noSaves {
		return current, errBroken
	}

	s.saves--

	//nolint:wrapcheck // The test compares the error.
	return s.MemoryStore.Save(ctx, current, taken...)
}

func (s *faultyStore) allow(saves int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.saves = saves
}

// fixture is a Runner with one open connection.
type fixture struct {
	runner   *session.Runner
	rules    *engine.Engine
	stations *registry.Memory
	sent     *sentFrames
	store    *faultyStore
	conn     session.Connection
}

// newFixture opens a connection of the subprotocol on a Runner with the given
// Config, whose Engine, Store and Sender it sets.
func newFixture(
	t *testing.T, subprotocol string, config session.Config,
) fixture {
	t.Helper()

	stations := new(registry.Memory)

	err := stations.Create(t.Context(), registry.New(station))
	if err != nil {
		t.Fatal(err)
	}

	fix := fixture{
		//nolint:exhaustruct_v5 // The versions of the tests, no Decider.
		rules: engine.New(engine.Config{
			Stations: stations,
			Store16:  memstore16.New(), Store21: memstore21.New(),
		}),
		stations: stations,
		sent:     new(sentFrames),
		store:    new(faultyStore),
		runner:   nil,
		conn:     connection(firstConn, subprotocol),
	}
	fix.store.allow(allSaves)

	config.Engine = func() *engine.Engine { return fix.rules }
	config.Store = fix.store
	config.Sender = fix.sent
	fix.runner = session.New(config)

	err = fix.runner.Open(t.Context(), fix.conn)
	if err != nil {
		t.Fatalf(openFailed, err)
	}

	return fix
}

func newFixture16(t *testing.T) fixture {
	t.Helper()

	return newFixture(t, engine.OCPP16, noConfig())
}

// noConfig returns a Config with the defaults.
func noConfig() session.Config {
	return session.Config{
		Engine: nil, Store: nil, Sender: nil, Receive: nil, Exchange: nil,
		Timeout: defaultTimeout, Now: nil,
	}
}

func connection(connectionID, subprotocol string) session.Connection {
	return session.Connection{
		StationID: station, ConnectionID: connectionID,
		Subprotocol: subprotocol,
	}
}

// open starts the session of the connection of the fixture.
func (fix fixture) open(t *testing.T) {
	t.Helper()

	err := fix.runner.Open(t.Context(), fix.conn)
	if err != nil {
		t.Fatalf(openFailed, err)
	}
}

func (fix fixture) take(t *testing.T, frame string) error {
	t.Helper()

	//nolint:wrapcheck // The test compares the error.
	return fix.runner.Frame(t.Context(), fix.conn, []byte(frame), receivedAt)
}

func (fix fixture) frame(t *testing.T, frame string) {
	t.Helper()

	err := fix.take(t, frame)
	if err != nil {
		t.Fatalf("Frame(%s): %v", frame, err)
	}
}

// result is what [session.Runner.Call] returned.
type result struct {
	message engine.Message
	err     error
}

func (fix fixture) command(t *testing.T, call string) session.Command {
	t.Helper()

	message, err := fix.rules.Read(fix.conn.Subprotocol, []byte(call))
	if err != nil {
		t.Fatalf("Read(%s): %v", call, err)
	}

	return session.Command{
		// The identity has no case.
		StationID:   strings.ToLower(station),
		Subprotocol: fix.conn.Subprotocol,
		Call:        message,
	}
}

func (fix fixture) call(t *testing.T, call string) error {
	t.Helper()

	_, err := fix.runner.Call(t.Context(), fix.command(t, call))

	return err //nolint:wrapcheck // The test compares the error.
}

// callAsync runs Call and gives its result on a channel.
func (fix fixture) callAsync(
	ctx context.Context, t *testing.T, call string,
) <-chan result {
	t.Helper()

	results := make(chan result, oneFrame)
	command := fix.command(t, call)

	go func() {
		message, err := fix.runner.Call(ctx, command)
		results <- result{message: message, err: err}
	}()

	return results
}

// wantQueued waits until a CALL is in the outbox of the station.
func (fix fixture) wantQueued(t *testing.T) {
	t.Helper()

	for end := time.Now().Add(longWait); time.Now().Before(end); {
		current, err := fix.store.Load(t.Context(), fix.conn.StationID)
		if err != nil {
			t.Fatalf("Load: %v", err)
		}

		if len(current.Outbox) >= oneFrame {
			return
		}

		time.Sleep(time.Millisecond)
	}

	t.Fatal("no CALL waits in the outbox")
}

func wantAnswer(t *testing.T, results <-chan result, frame string) {
	t.Helper()

	got := <-results
	if got.err != nil || string(got.message.Frame) != frame {
		t.Errorf("Call = %s, %v, want %s", got.message.Frame, got.err, frame)
	}
}

// wantBroken checks an error that crossed the Exchange: only its text did.
func wantBroken(t *testing.T, got error) {
	t.Helper()

	if got == nil || !strings.Contains(got.Error(), errBroken.Error()) {
		t.Errorf(wantFault, got, errBroken)
	}
}

func wantError(t *testing.T, got, want error) {
	t.Helper()

	if !errors.Is(got, want) {
		t.Errorf(wantFault, got, want)
	}
}

// OCPP-J section 4.1.1: the CSMS answers each CALL of the station.
func TestFrame_AnswersCall(t *testing.T) {
	t.Parallel()

	fix := newFixture16(t)
	fix.frame(t, heartbeat)
	fix.sent.want(t, answered)
}

// The queue delivers a frame at least once. A repeat gets no second answer in
// OCPP 1.6, where a station needs a new message ID for each CALL (OCPP-J 1.6
// section 4.1.4).
func TestFrame_RepeatedCall(t *testing.T) {
	t.Parallel()

	fix := newFixture16(t)
	fix.frame(t, heartbeat)
	fix.frame(t, heartbeat)
	fix.sent.want(t, answered)
}

// A station of OCPP 2.1 may send a CALL again with the same message ID (Part 4,
// section 4.1.4), and then waits for its answer again.
func TestFrame_RetriedCall(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, engine.OCPP21, noConfig())
	fix.frame(t, bootCall)
	fix.frame(t, bootCall)

	// The second answer has the time of now (G02.FR.03).
	fix.sent.want(t, bootAnswer, bootAnswer)
}

// A frame without a session changes nothing: its connection can be over. It
// counts after Open.
func TestFrame_WithoutSession(t *testing.T) {
	t.Parallel()

	fix := newFixture16(t)

	err := fix.store.Delete(t.Context(), station, firstConn)
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}

	const invalid = `[3,"clear-1"]`

	wantError(t, fix.take(t, heartbeat), ocppcore.ErrNoSession)
	wantError(t, fix.take(t, invalid), session.ErrHandled)
	fix.sent.want(t)

	_, err = fix.store.Load(t.Context(), station)
	wantError(t, err, ocppcore.ErrNoSession)

	fix.open(t)
	fix.frame(t, heartbeat)
	fix.sent.want(t, answered)
}

// A frame leaves the session of another connection alone: its own connection
// can be the older one. Open ends that session, so the frames of the station
// count also when a late Open left it.
func TestFrame_OtherSession(t *testing.T) {
	t.Parallel()

	fix := newFixture16(t)
	fix.frame(t, heartbeat)

	results := fix.callAsync(t.Context(), t, clearCall)
	fix.sent.want(t, answered, clearCall)

	fix.conn = connection(newerConn, engine.OCPP16)
	wantError(t, fix.take(t, heartbeat), ocppcore.ErrNoSession)
	fix.sent.want(t, answered, clearCall)

	fix.open(t)
	wantError(t, (<-results).err, session.ErrNoAnswer)
	fix.frame(t, heartbeat)
	fix.sent.want(t, answered, clearCall, answered)

	// The message IDs of the replaced connection are gone.
	seen, err := fix.store.Seen(t.Context(), ocppcore.MessageKey{
		Identity: station, ConnectionId: firstConn,
		Sender: ocppcore.StationToCSMS, MessageId: "19223201",
	})
	if err != nil || seen {
		t.Errorf("Seen = %t, %v, want false", seen, err)
	}
}

// An answer that breaks the frame format ends its CALL, and the next one goes
// out.
func TestFrame_InvalidAnswer(t *testing.T) {
	t.Parallel()

	fix := newFixture16(t)
	first := fix.callAsync(t.Context(), t, clearCall)
	fix.sent.want(t, clearCall)

	second := fix.callAsync(t.Context(), t, unlockCall)
	fix.wantQueued(t)

	const unknown, invalid = `[3,"other"]`, `[3,"clear-1"]`

	wantError(t, fix.take(t, unknown), session.ErrHandled)
	fix.sent.want(t, clearCall)
	wantError(t, fix.take(t, invalid), session.ErrHandled)
	wantError(t, (<-first).err, session.ErrInvalidAnswer)
	fix.sent.want(t, clearCall, unlockCall)
	fix.frame(t, unlockResult)
	wantAnswer(t, second, unlockResult)
}

// While a Charge Point is Pending, the CSMS starts no transaction (OCPP 1.6
// section 4.2), also when the CALL waited in the outbox before.
func TestFrame_BootDropsQueuedCall(t *testing.T) {
	t.Parallel()

	const (
		boot = `[2,"b","BootNotification",` +
			`{"chargePointVendor":"V","chargePointModel":"M"}]`
		start = `[2,"s","RemoteStartTransaction",{"idTag":"TAG1"}]`
	)

	fix := newFixture16(t)
	first := fix.callAsync(t.Context(), t, clearCall)
	fix.sent.want(t, clearCall)

	queued := fix.callAsync(t.Context(), t, start)
	fix.wantQueued(t)
	fix.frame(t, boot)
	wantError(t, (<-queued).err, engine.ErrNotAccepted)
	fix.frame(t, clearResult)
	wantAnswer(t, first, clearResult)
	fix.sent.want(t, clearCall, bootAnswer)
}

// The caller of Frame closes the connection of a station with a wrong serial
// number (OCPP 2.0.1 and 2.1, B01.FR.12). When it cannot, the frame comes
// again and must give the same fault.
func TestFrame_WrongSerialNumberAgain(t *testing.T) {
	t.Parallel()

	config := noConfig()
	config.Receive = func(
		ctx context.Context,
		_ session.Connection,
		_ engine.Message,
		handle func(context.Context) (engine.Step, error),
	) (engine.Step, error) {
		step, err := handle(ctx)
		// The engine takes no message with this fault.
		step.Fault, step.Taken = engine.ErrWrongSerialNumber, nil

		return step, err
	}

	fix := newFixture(t, engine.OCPP21, config)
	for range twice {
		wantError(t, fix.take(t, bootCall), engine.ErrWrongSerialNumber)
	}
}

// A message with an unknown type is ignored (OCPP-J section 4.1.3), and so is
// an answer that nobody waits for (section 4.1.4).
func TestFrame_Dropped(t *testing.T) {
	t.Parallel()

	fix := newFixture16(t)
	fix.frame(t, `[9,"19223201",{}]`)
	fix.frame(t, clearResult)
	fix.sent.want(t)
}

// "The Charging Station/CSMS SHALL respond with a RPC Framework:
// CALLRESULTERROR" (OCPP 2.1 Part 2, Generic Requirements, FR.06). After an
// error other than ErrHandled, the caller handles the same frame again, and
// the CALLRESULTERROR that did not go out must go out then.
func TestFrame_RepeatSendsLostRefusal(t *testing.T) {
	t.Parallel()

	const invalid = `[3,"clear-1",{"status":"Done"}]`

	fix := newFixture(t, engine.OCPP21, noConfig())
	results := fix.callAsync(t.Context(), t, clearCall)
	fix.sent.want(t, clearCall)

	fix.sent.fail(errBroken)
	wantError(t, fix.take(t, invalid), errBroken)
	wantAnswer(t, results, invalid)

	fix.sent.fail(nil)
	fix.frame(t, invalid)

	if got := fix.sent.all(); len(got) != twice {
		t.Errorf("sent %q, want a CALLRESULTERROR after the CALL", got)
	}
}

// Without an Exchange, Call waits for its turn behind a frame of the station.
// A caller that ends meanwhile gets its error, and its CALL never goes out.
func TestCall_EndsWhileFrameIsHandled(t *testing.T) {
	t.Parallel()

	handling, resume := make(chan struct{}), make(chan struct{})
	config := noConfig()
	config.Receive = func(
		ctx context.Context,
		_ session.Connection,
		_ engine.Message,
		handle func(context.Context) (engine.Step, error),
	) (engine.Step, error) {
		close(handling)
		<-resume

		return handle(ctx)
	}

	fix := newFixture(t, engine.OCPP16, config)
	frames := make(chan error, oneFrame)

	go func() {
		frames <- fix.runner.Frame(
			context.Background(), fix.conn, []byte(heartbeat), receivedAt,
		)
	}()

	<-handling

	ctx, end := context.WithCancel(t.Context())
	end()

	results := fix.callAsync(ctx, t, unlockCall)

	close(resume)

	err := <-frames
	if err != nil {
		t.Fatalf("Frame: %v", err)
	}

	wantError(t, (<-results).err, context.Canceled)
	fix.sent.want(t, answered)
}

// A malformed CALL gets a CALLERROR (OCPP-J section 4.2.3).
func TestFrame_Malformed(t *testing.T) {
	t.Parallel()

	fix := newFixture16(t)
	err := fix.take(t, malformed)
	wantError(t, err, session.ErrHandled)

	if _, ok := errors.AsType[*engine.MalformedError](err); !ok {
		t.Errorf("error = %v, want a MalformedError", err)
	}

	fix.sent.want(t, `[4,"19223201",`)

	// The answer did not go out, so the frame must come again.
	fix.sent.fail(errBroken)

	err = fix.take(t, malformed)
	wantError(t, err, errBroken)

	if errors.Is(err, session.ErrHandled) {
		t.Errorf("error = %v, want none of ErrHandled", err)
	}
}

// The program gives each connection a subprotocol that the engine serves.
func TestFrame_UnknownVersion(t *testing.T) {
	t.Parallel()

	fix := newFixture16(t)
	fix.conn.Subprotocol = "ocpp1.5"
	wantError(t, fix.take(t, heartbeat), engine.ErrUnknownVersion)
}

// A Step with a Fault is saved: its answer goes out, and a repeat of the frame
// changes nothing.
func TestFrame_Fault(t *testing.T) {
	t.Parallel()

	config := noConfig()
	config.Receive = func(
		ctx context.Context,
		_ session.Connection,
		_ engine.Message,
		handle func(context.Context) (engine.Step, error),
	) (engine.Step, error) {
		step, err := handle(ctx)
		step.Fault = errBroken

		return step, err
	}

	fix := newFixture(t, engine.OCPP16, config)
	err := fix.take(t, heartbeat)
	wantError(t, err, session.ErrHandled)
	wantError(t, err, errBroken)
	fix.frame(t, heartbeat)
	fix.sent.want(t, answered)
}

// After an error of the engine nothing is saved, so the next delivery of the
// frame is handled.
func TestFrame_NotHandled(t *testing.T) {
	t.Parallel()

	broken := true
	config := noConfig()
	config.Receive = func(
		ctx context.Context,
		conn session.Connection,
		message engine.Message,
		handle func(context.Context) (engine.Step, error),
	) (engine.Step, error) {
		if conn.StationID != station || message.Action != "Heartbeat" {
			t.Errorf("Receive(%v, %v)", conn, message)
		}

		if broken {
			return engine.Step{}, errBroken
		}

		return handle(ctx)
	}

	fix := newFixture(t, engine.OCPP16, config)
	wantError(t, fix.take(t, heartbeat), errBroken)

	broken = false

	fix.frame(t, heartbeat)
	fix.sent.want(t, answered)
}

// An answer that was saved but not written goes out with the next delivery of
// its CALL.
func TestFrame_RepeatSendsLostAnswer(t *testing.T) {
	t.Parallel()

	fix := newFixture16(t)
	fix.sent.fail(errBroken)
	wantError(t, fix.take(t, heartbeat), errBroken)

	fix.sent.fail(nil)
	fix.frame(t, heartbeat)
	fix.sent.want(t, answered)
}

// Frame reports each save that fails: before the answer goes out, and after.
func TestFrame_SaveFails(t *testing.T) {
	t.Parallel()

	for saves, sent := range [][]string{{}, {answered}} {
		fix := newFixture16(t)
		fix.store.allow(saves)
		wantError(t, fix.take(t, heartbeat), errBroken)
		fix.sent.want(t, sent...)
	}
}

// A SEND of OCPP 2.1 gets no answer. One that breaks the spec is a fault, and
// only once.
func TestFrame_Send(t *testing.T) {
	t.Parallel()

	const invalid = `[6,"send-1","NotifyPeriodicEventStream",{}]`

	fix := newFixture(t, engine.OCPP21, noConfig())
	err := fix.take(t, invalid)
	wantError(t, err, session.ErrHandled)
	wantError(t, err, engine.ErrDropped)
	fix.frame(t, invalid)
	fix.sent.want(t)
}

// A second Open of a connection keeps its session: the CALL in flight still
// gets its answer.
func TestOpen_Repeated(t *testing.T) {
	t.Parallel()

	fix := newFixture16(t)
	results := fix.callAsync(t.Context(), t, clearCall)
	fix.sent.want(t, clearCall)

	err := fix.runner.Open(t.Context(), fix.conn)
	if err != nil {
		t.Fatalf(openFailed, err)
	}

	fix.frame(t, clearResult)
	wantAnswer(t, results, clearResult)
}

// A newer connection ends the wait of the callers of the older one, and a late
// Closed of the older one ends nothing.
func TestOpen_Replaces(t *testing.T) {
	t.Parallel()

	fix := newFixture16(t)
	older := fix.conn
	first := fix.callAsync(t.Context(), t, clearCall)
	fix.sent.want(t, clearCall)

	fix.conn = connection(newerConn, engine.OCPP16)

	err := fix.runner.Open(t.Context(), fix.conn)
	if err != nil {
		t.Fatalf(openFailed, err)
	}

	wantError(t, (<-first).err, session.ErrNoAnswer)

	second := fix.callAsync(t.Context(), t, unlockCall)
	fix.sent.want(t, clearCall, unlockCall)

	err = fix.runner.Closed(t.Context(), older)
	if err != nil {
		t.Fatalf(closedFailed, err)
	}

	fix.frame(t, unlockResult)
	wantAnswer(t, second, unlockResult)
}

// The CSMS sends one CALL at a time (OCPP-J section 4.1.1), and the next one
// after the answer.
func TestCall_OneInFlight(t *testing.T) {
	t.Parallel()

	fix := newFixture16(t)
	first := fix.callAsync(t.Context(), t, clearCall)
	fix.sent.want(t, clearCall)

	second := fix.callAsync(t.Context(), t, unlockCall)

	// An answer of the CSMS does not wait for the CALL in flight.
	fix.frame(t, heartbeat)
	fix.sent.want(t, clearCall, answered)

	fix.frame(t, clearResult)
	wantAnswer(t, first, clearResult)
	fix.sent.want(t, clearCall, answered, unlockCall)
	fix.frame(t, unlockResult)
	wantAnswer(t, second, unlockResult)
}

// A station without a connection of the OCPP version of the CALL is offline.
func TestCall_Offline(t *testing.T) {
	t.Parallel()

	fix := newFixture16(t)

	command := fix.command(t, clearCall)
	command.Subprotocol = engine.OCPP21
	_, err := fix.runner.Call(t.Context(), command)
	wantError(t, err, session.ErrOffline)

	for range twice {
		err = fix.runner.Closed(t.Context(), fix.conn)
		if err != nil {
			t.Fatalf(closedFailed, err)
		}
	}

	wantError(t, fix.call(t, clearCall), session.ErrOffline)
	fix.sent.want(t)
}

// A connection that closes ends the wait of the callers of its station. The
// station may have run the CALL that went out, and never got the next one.
func TestCall_ClosedWhileWaiting(t *testing.T) {
	t.Parallel()

	fix := newFixture16(t)
	results := fix.callAsync(t.Context(), t, clearCall)
	fix.sent.want(t, clearCall)

	queued := fix.callAsync(t.Context(), t, unlockCall)
	fix.wantQueued(t)

	err := fix.runner.Closed(t.Context(), fix.conn)
	if err != nil {
		t.Fatalf(closedFailed, err)
	}

	wantError(t, (<-results).err, session.ErrNoAnswer)
	wantError(t, (<-queued).err, session.ErrOffline)
	fix.sent.want(t, clearCall)
}

// The CSMS does not send a CALL that breaks the spec: this one has a password
// that is too short (OCPP 1.6 Security Whitepaper, A00.FR.205).
func TestCall_Invalid(t *testing.T) {
	t.Parallel()

	fix := newFixture16(t)
	err := fix.call(t, `[2,"p-1","ChangeConfiguration",`+
		`{"key":"AuthorizationKey","value":"short"}]`)
	wantError(t, err, engine.ErrInvalidCall)
	fix.sent.want(t)
}

// A CALLRESULT of OCPP 2.1 that breaks the spec gets a CALLRESULTERROR (Part
// 2, Generic Requirements, FR.06), and the caller gets the CALLRESULT.
func TestCall_InvalidResult(t *testing.T) {
	t.Parallel()

	const invalid = `[3,"clear-1",{"status":"Done"}]`

	fix := newFixture(t, engine.OCPP21, noConfig())
	results := fix.callAsync(t.Context(), t, clearCall)
	fix.sent.want(t, clearCall)
	fix.frame(t, invalid)
	wantAnswer(t, results, invalid)
	fix.sent.want(t, clearCall, `[5,"clear-1",`)
}

// Without an answer in time the caller gets ErrNoAnswer, and the next CALL can
// go out.
func TestCall_NoAnswer(t *testing.T) {
	t.Parallel()

	config := noConfig()
	config.Timeout = shortWait

	fix := newFixture(t, engine.OCPP16, config)
	wantError(t, fix.call(t, clearCall), session.ErrNoAnswer)

	results := fix.callAsync(t.Context(), t, unlockCall)
	fix.sent.want(t, clearCall, unlockCall)
	fix.frame(t, unlockResult)
	wantAnswer(t, results, unlockResult)
}

// A CALL that has no turn goes out when the one before it times out, although
// the station sends nothing. Its caller gave up later.
func TestCall_AfterTimeout(t *testing.T) {
	t.Parallel()

	config := noConfig()
	config.Timeout = time.Second

	fix := newFixture(t, engine.OCPP16, config)

	// The caller stops waiting, and the CALL stays on the wire.
	ctx, cancel := context.WithTimeout(t.Context(), shortWait)
	defer cancel()

	first := fix.callAsync(ctx, t, clearCall)
	fix.sent.want(t, clearCall)
	wantError(t, (<-first).err, context.DeadlineExceeded)

	second := fix.callAsync(t.Context(), t, unlockCall)
	fix.wantQueued(t)
	fix.sent.want(t, clearCall, unlockCall)
	fix.frame(t, unlockResult)
	wantAnswer(t, second, unlockResult)
}

// The caller of a CALL that never had a turn hears that it did not go out.
func TestCall_NotSent(t *testing.T) {
	t.Parallel()

	var guard sync.Mutex

	now := receivedAt
	config := noConfig()
	config.Timeout = shortWait
	config.Now = func() time.Time {
		guard.Lock()
		defer guard.Unlock()

		return now
	}

	fix := newFixture(t, engine.OCPP16, config)

	// The clock stands still, so the first CALL stays on the wire.
	first := fix.callAsync(t.Context(), t, clearCall)
	fix.sent.want(t, clearCall)
	wantError(t, fix.call(t, unlockCall), session.ErrNotSent)
	wantError(t, (<-first).err, session.ErrNoAnswer)

	guard.Lock()

	now = now.Add(time.Hour)

	guard.Unlock()
	fix.frame(t, heartbeat)
	fix.sent.want(t, clearCall, answered)
}

// A CALL that times out in the store ends the wait of its caller at once.
func TestCall_Expired(t *testing.T) {
	t.Parallel()

	clock, config := new(lateClock), noConfig()
	config.Now = clock.now

	fix := newFixture(t, engine.OCPP16, config)
	results := fix.callAsync(t.Context(), t, clearCall)
	fix.sent.want(t, clearCall)

	clock.move(ocppcore.ResponseTimeout)
	fix.frame(t, heartbeat)

	select {
	case got := <-results:
		wantError(t, got.err, session.ErrNoAnswer)
	case <-time.After(longWait):
		t.Error("the caller still waits")
	}
}

// A CALL that waits in the outbox when its caller gives up never goes out.
func TestCall_CanceledWhileQueued(t *testing.T) {
	t.Parallel()

	fix := newFixture16(t)
	first := fix.callAsync(t.Context(), t, clearCall)
	fix.sent.want(t, clearCall)

	ctx, cancel := context.WithTimeout(t.Context(), shortWait)
	defer cancel()

	second := fix.callAsync(ctx, t, unlockCall)
	wantError(t, (<-second).err, context.DeadlineExceeded)
	fix.frame(t, clearResult)
	wantAnswer(t, first, clearResult)
	fix.sent.want(t, clearCall)
}

// Call reports that it could not take back the CALL.
func TestCall_CancelFails(t *testing.T) {
	t.Parallel()

	fix := newFixture16(t)
	first := fix.callAsync(t.Context(), t, clearCall)
	fix.sent.want(t, clearCall)

	// The next CALL is saved, and nothing after it.
	fix.store.allow(oneFrame)

	ctx, cancel := context.WithTimeout(t.Context(), shortWait)
	defer cancel()

	got := <-fix.callAsync(ctx, t, unlockCall)
	wantError(t, got.err, context.DeadlineExceeded)
	wantError(t, got.err, errBroken)

	fix.store.allow(allSaves)
	fix.frame(t, clearResult)
	wantAnswer(t, first, clearResult)
}

// Call gives back the text of the error of the Sender.
func TestCall_SendFails(t *testing.T) {
	t.Parallel()

	fix := newFixture16(t)
	fix.sent.fail(errBroken)

	err := fix.call(t, clearCall)
	wantBroken(t, err)
}

// The fault of an earlier CALL ends the wait of a caller. Its own CALL then
// never goes out, because the caller may send the command again.
func TestCall_OtherSendFails(t *testing.T) {
	t.Parallel()

	const reset = `[2,"reset-1","Reset",{"type":"Hard"}]`

	clock, config := new(lateClock), noConfig()
	config.Now = clock.now

	fix := newFixture(t, engine.OCPP16, config)
	fix.callAsync(t.Context(), t, clearCall)
	fix.sent.want(t, clearCall)
	fix.callAsync(t.Context(), t, unlockCall)
	fix.wantQueued(t)

	clock.move(ocppcore.ResponseTimeout)
	fix.sent.fail(errBroken)

	err := fix.call(t, reset)
	wantBroken(t, err)

	clock.move(twice * ocppcore.ResponseTimeout)
	fix.sent.fail(nil)
	fix.frame(t, heartbeat)
	fix.sent.want(t, clearCall, answered)
}

// closedFailed and workFailed report an error of Closed and Work.
const (
	closedFailed = "Closed: %v"
	workFailed   = "Work: %v"
)

// firstWork is the place of the first work that was posted.
const firstWork = 0

// shared is an Exchange of two Runners on one store: one has the callers, and
// the other one has the frames. It keeps the work, to do it again.
type shared struct {
	session.Exchange

	worker *session.Runner
	posted [][]byte
}

func (s *shared) Post(
	ctx context.Context, stationID string, work []byte,
) error {
	s.posted = append(s.posted, work)

	//nolint:wrapcheck // The test compares the error.
	return s.worker.Work(ctx, stationID, work)
}

// replies is the part of an Exchange that brings the replies back.
type replies struct {
	callers map[string]chan []byte
	mu      sync.Mutex
}

func (*replies) Post(context.Context, string, []byte) error {
	return errBroken
}

func (r *replies) Expect() (string, <-chan []byte, func()) {
	r.mu.Lock()
	defer r.mu.Unlock()

	address := strings.Repeat("a", len(r.callers)+oneFrame)
	r.callers[address] = make(chan []byte, twice)

	return address, r.callers[address], func() {}
}

func (r *replies) Reply(
	_ context.Context, address string, reply []byte,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Two cores can both answer a caller that has gone. Like the queue, this
	// keeps the first replies and never blocks a core.
	select {
	case r.callers[address] <- reply:
	default:
	}

	return nil
}

// newShared returns the fixture of the Runner with the frames, and a Runner
// for the callers.
func newShared(t *testing.T) (fixture, *session.Runner, *shared) {
	t.Helper()

	back := newReplies()
	config := noConfig()
	config.Exchange = back
	worker := newFixture(t, engine.OCPP16, config)

	link := &shared{Exchange: back, worker: worker.runner, posted: nil}
	config.Engine = func() *engine.Engine { return worker.rules }
	config.Store = worker.store
	config.Exchange = link

	return worker, session.New(config), link
}

// The answer to a CALL reaches its caller, also when another instance has the
// frames of the station.
func TestCall_AcrossInstances(t *testing.T) {
	t.Parallel()

	worker, callers, link := newShared(t)
	fix := worker
	fix.runner = callers

	results := fix.callAsync(t.Context(), t, clearCall)
	worker.sent.want(t, clearCall)

	// The queue can deliver the work twice. The CALL goes out once.
	err := worker.runner.Work(t.Context(), station, link.posted[firstWork])
	if err != nil {
		t.Errorf(workFailed, err)
	}

	worker.frame(t, clearResult)
	wantAnswer(t, results, clearResult)
	worker.sent.want(t, clearCall)

	err = worker.runner.Closed(t.Context(), worker.conn)
	if err != nil {
		t.Fatalf(closedFailed, err)
	}

	wantError(t, fix.call(t, unlockCall), session.ErrOffline)
}

// A caller that ends while its work goes to the queue cannot know whether the
// CALL goes out. The error has the cause of the end.
func TestCall_EndsWhilePosting(t *testing.T) {
	t.Parallel()

	config := noConfig()
	config.Exchange = newReplies()

	fix := newFixture(t, engine.OCPP16, config)
	ctx, end := context.WithCancelCause(t.Context())
	end(session.ErrNoAnswer)

	wantError(t, (<-fix.callAsync(ctx, t, clearCall)).err, session.ErrNoAnswer)
}

// late returns work, a posted clearCall, with frame in its place, as if its
// caller had given up.
func late(t *testing.T, work []byte, frame string) []byte {
	t.Helper()

	var fields map[string]any

	err := json.Unmarshal(work, &fields)
	if err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	fields["until"] = "2013-02-01T20:53:32Z"
	fields["frame"] = []byte(frame)

	changed, err := json.Marshal(fields)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	return changed
}

// The queue can deliver the work of a CALL after its deadline. A CALL that went
// out before keeps its caller, and a new one does not go out.
func TestWork_AfterDeadline(t *testing.T) {
	t.Parallel()

	for frame, want := range map[string]error{
		clearCall: nil, unlockCall: session.ErrNotSent,
	} {
		worker, callers, link := newShared(t)
		fix := worker
		fix.runner = callers

		results := fix.callAsync(t.Context(), t, clearCall)
		worker.sent.want(t, clearCall)

		err := worker.runner.Work(
			t.Context(), station, late(t, link.posted[firstWork], frame),
		)
		if err != nil {
			t.Errorf(workFailed, err)
		}

		worker.frame(t, clearResult)

		if got := <-results; !errors.Is(got.err, want) {
			t.Errorf("%s: error = %v, want %v", frame, got.err, want)
		}

		worker.sent.want(t, clearCall)
	}
}

// Work that nobody can read is dropped.
func TestWork_unreadable(t *testing.T) {
	t.Parallel()

	fix := newFixture16(t)
	wantError(t, fix.runner.Work(t.Context(), station, []byte("{")),
		session.ErrHandled)
	fix.sent.want(t)
}

// A CALL of the CSMS waits until the frame of the station is handled, so it
// never overtakes the answer (OCPP-J section 4.1.1).
func TestCall_WhileFrameIsHandled(t *testing.T) {
	t.Parallel()

	handling, resume := make(chan struct{}), make(chan struct{})
	config := noConfig()
	config.Receive = func(
		ctx context.Context,
		_ session.Connection,
		message engine.Message,
		handle func(context.Context) (engine.Step, error),
	) (engine.Step, error) {
		if message.Kind == engine.KindCall {
			close(handling)
			<-resume
		}

		return handle(ctx)
	}

	fix := newFixture(t, engine.OCPP16, config)
	frames := make(chan error, oneFrame)

	go func() {
		frames <- fix.runner.Frame(
			context.Background(), fix.conn, []byte(heartbeat), receivedAt,
		)
	}()

	<-handling

	results := fix.callAsync(t.Context(), t, clearCall)

	time.Sleep(shortWait)
	fix.sent.want(t)
	close(resume)

	err := <-frames
	if err != nil {
		t.Fatalf("Frame: %v", err)
	}

	fix.sent.want(t, answered, clearCall)
	fix.frame(t, clearResult)
	wantAnswer(t, results, clearResult)
}

// answerCall waits for the CALL number index of the CSMS, and answers it.
func (fix fixture) answerCall(t *testing.T, index int) {
	t.Helper()

	for end := time.Now().Add(longWait); len(fix.sent.all()) <= index; {
		if time.Now().After(end) {
			t.Fatalf("sent %d CALLs, want more", index)
		}

		time.Sleep(time.Millisecond)
	}

	_, rest, _ := strings.Cut(fix.sent.all()[index], `[2,"`)
	messageID, _, _ := strings.Cut(rest, `"`)

	fix.frame(t, strings.Replace(clearResult, clearID, messageID, oneFrame))
}

// Many callers and frames at once lose no answer.
func TestRunner_Concurrent(t *testing.T) {
	t.Parallel()

	const callers = 20

	fix := newFixture16(t)

	var group sync.WaitGroup

	for index := range callers {
		messageID := clearID + strings.Repeat("x", index)

		group.Go(func() {
			got := <-fix.callAsync(t.Context(), t, strings.Replace(
				clearCall, clearID, messageID, oneFrame,
			))
			if got.err != nil || got.message.ID != messageID {
				t.Errorf("Call = %v, %v, want the answer to %s",
					got.message, got.err, messageID)
			}
		})
	}

	for index := range callers {
		fix.answerCall(t, index)
	}

	group.Wait()
}

// joined is an Exchange whose work goes to the Runner that next names. After
// the work is stored, Post returns the error of posted.
type joined struct {
	session.Exchange

	next   func() *session.Runner
	posted func() error
}

func (j joined) Post(
	ctx context.Context, stationID string, work []byte,
) error {
	err := j.next().Work(context.WithoutCancel(ctx), stationID, work)
	if err != nil {
		return err //nolint:wrapcheck // The test compares the error.
	}

	return j.posted()
}

// newReplies returns the part of an Exchange that brings the replies back.
func newReplies() *replies {
	return &replies{callers: map[string]chan []byte{}, mu: sync.Mutex{}}
}

// The clocks of two instances differ. The one that wakes the session can find
// that the CALL in flight has some milliseconds left. It wakes the session
// again, so the CALL behind it goes out.
func TestCall_WakeOnASlowerClock(t *testing.T) {
	t.Parallel()

	const (
		timeout = 400 * time.Millisecond
		behind  = 20 * time.Millisecond
		// commands is how much of the work comes from the two callers.
		commands = 2
	)

	var (
		ahead, slow *session.Runner
		posts       atomic.Int64
	)

	config := noConfig()
	config.Timeout, config.Now = timeout, time.Now
	config.Exchange = joined{
		Exchange: newReplies(),
		next: func() *session.Runner {
			if posts.Add(oneFrame) <= commands {
				return ahead
			}

			return slow
		},
		posted: func() error { return nil },
	}
	fix := newFixture(t, engine.OCPP16, config)
	ahead = fix.runner

	config.Engine = func() *engine.Engine { return fix.rules }
	config.Store, config.Sender = fix.store, fix.sent
	config.Now = func() time.Time { return time.Now().Add(-behind) }
	slow = session.New(config)

	fix.callAsync(t.Context(), t, clearCall)
	fix.sent.want(t, clearCall)
	time.Sleep(timeout / commands)
	fix.callAsync(t.Context(), t, unlockCall)
	fix.sent.want(t, clearCall, unlockCall)
}

// The queue can store the work of a caller that ends, and still return an
// error. The CALL then does not go out.
func TestCall_EndsAfterPosting(t *testing.T) {
	t.Parallel()

	var (
		fix    fixture
		once   sync.Once
		ending atomic.Bool
	)

	ctx, end := context.WithCancel(t.Context())
	config := noConfig()
	config.Exchange = joined{
		Exchange: newReplies(),
		next:     func() *session.Runner { return fix.runner },
		posted: func() error {
			if !ending.Load() {
				return nil
			}

			var err error

			once.Do(func() {
				end()

				err = ctx.Err()
			})

			return err //nolint:wrapcheck // the error of ctx is the fault.
		},
	}
	fix = newFixture(t, engine.OCPP16, config)

	first := fix.callAsync(t.Context(), t, clearCall)
	fix.sent.want(t, clearCall)

	ending.Store(true)

	wantError(t, (<-fix.callAsync(ctx, t, unlockCall)).err, context.Canceled)
	fix.frame(t, clearResult)
	wantAnswer(t, first, clearResult)
	fix.sent.want(t, clearCall)
}

// A session can stay behind when its connection has closed. Nobody can use its
// frames any more, so a wake of it is done: the queue must not give it again
// for ever, before the next Connect of the station.
func TestWork_WakeOffline(t *testing.T) {
	t.Parallel()

	fix := newFixture16(t)
	fix.sent.fail(session.ErrOffline)

	err := fix.take(t, heartbeat)
	wantError(t, err, session.ErrOffline)

	err = fix.runner.Work(t.Context(), station, []byte(`{}`))
	if err != nil {
		t.Errorf(workFailed, err)
	}
}
