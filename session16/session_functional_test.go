//go:build !unit && !integration

package session16

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/evcorehq/ocpp16/chargepoint"
	"github.com/evcorehq/ocpp16j"
	"github.com/evcorehq/ocppcore"
)

// Frames in the layout of OCPP-J 1.6 sections 4.2.1 and 4.2.2, with the
// Payloads of the Heartbeat (section 4.6) and Reset (section 5.14)
// examples.
const (
	heartbeatCall   = `[2,"19223201","Heartbeat",{}]`
	heartbeatResult = `[3,"19223201",` + heartbeatAnswer + `]`
	resetResult     = `[3,"reset-1",{"status":"Accepted"}]`
	unlockResult    = `[3,"unlock-1",{"status":"Unlocked"}]`
	resetPayload    = `{"type":"Hard"}`
	unlockPayload   = `{"connectorId":1}`
	heartbeatAnswer = `{"currentTime":"2013-02-01T20:53:32.486Z"}`
)

// chargePoint is the identity as the Command API gives it.
const chargePoint chargepoint.Identity = identity

const (
	identity    = "CP001"
	firstConn   = "conn-1"
	newerConn   = "conn-2"
	resetId     = "reset-1"
	unlockId    = "unlock-1"
	shortWait   = 50 * time.Millisecond
	longWait    = time.Second
	noFrames    = 0
	oneFrame    = 1
	twoFrames   = 2
	firstFrame  = 0
	secondFrame = 1
)

// Texts of the test failures.
const (
	openFailed    = "Open: %v"
	wantMalformed = "Frame: %v, want ErrMalformed"
	wantNothing   = "sent %v, want nothing"
	wantBroken    = "Frame: %v, want errBroken"
	wantResult    = "sent %v, want the CALLRESULT"
)

var errBroken = errors.New("broken")

// sentFrames records the frames the Runner writes.
type sentFrames struct {
	frames []string
	err    error
	mu     sync.Mutex
}

func (s *sentFrames) Send(_ context.Context, _ Connection, frame []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.err != nil {
		return s.err
	}

	s.frames = append(s.frames, string(frame))

	return nil
}

func (s *sentFrames) all() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.frames)
}

// waitFor waits until count frames were sent.
func (s *sentFrames) waitFor(t *testing.T, count int) []string {
	t.Helper()

	deadline := time.Now().Add(longWait)
	for time.Now().Before(deadline) {
		if frames := s.all(); len(frames) >= count {
			return frames
		}

		time.Sleep(time.Millisecond)
	}

	t.Fatalf("sent %v, want %d frames", s.all(), count)

	return nil
}

type fixture struct {
	runner  *Runner
	sent    *sentFrames
	handled *int
}

// answerHeartbeat answers every CALL with the Heartbeat CALLRESULT of the
// spec example, and counts the calls.
func answerHeartbeat(count *int, err error) HandleFunc {
	return func(
		_ context.Context,
		_ chargepoint.Identity,
		call ocpp16j.Call,
		_ time.Time,
	) (ocpp16j.Message, error) {
		*count++

		result, buildErr := ocpp16j.NewCallResult(
			call.UniqueId(), json.RawMessage(heartbeatAnswer),
		)
		if buildErr != nil {
			return nil, fmt.Errorf("build: %w", buildErr)
		}

		return result, err
	}
}

func newFixture(t *testing.T, timeout time.Duration) fixture {
	t.Helper()

	handled := new(int)
	sent := &sentFrames{frames: nil, err: nil, mu: sync.Mutex{}}

	runner := New(Config{
		Store:    new(ocppcore.MemoryStore),
		Sender:   sent,
		Handle:   answerHeartbeat(handled, nil),
		Answered: nil,
		Lock:     nil,
		Timeout:  timeout,
		Now:      nil,
	})

	err := runner.Open(context.Background(), conn(firstConn))
	if err != nil {
		t.Fatalf(openFailed, err)
	}

	return fixture{runner: runner, sent: sent, handled: handled}
}

func conn(connectionId string) Connection {
	return Connection{Identity: identity, ConnectionId: connectionId}
}

func (fix fixture) frame(t *testing.T, frame string) {
	t.Helper()

	err := fix.runner.Frame(
		context.Background(), conn(firstConn), []byte(frame), time.Now(),
	)
	if err != nil {
		t.Fatalf("Frame: %v", err)
	}
}

func newCall(
	t *testing.T,
	messageId string,
	action ocpp16j.Action,
	payload string,
) ocpp16j.Call {
	t.Helper()

	uniqueId, err := ocpp16j.NewUniqueId(messageId)
	if err != nil {
		t.Fatalf("NewUniqueId: %v", err)
	}

	call, err := ocpp16j.NewCall(uniqueId, action, json.RawMessage(payload))
	if err != nil {
		t.Fatalf("NewCall: %v", err)
	}

	return call
}

// callAsync runs Runner.Call and returns its result on a channel.
func (fix fixture) callAsync(call ocpp16j.Call) <-chan answer {
	result := make(chan answer, oneFrame)

	go func() {
		message, err := fix.runner.Call(context.Background(), chargePoint, call)
		result <- answer{message: message, err: err}
	}()

	return result
}

// OCPP-J 1.6 section 4.1.1: the Central System answers each CALL of the
// Charge Point.
func TestFrame_AnswersCall(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)
	fix.frame(t, heartbeatCall)

	if got := fix.sent.all(); !slices.Equal(got, []string{heartbeatResult}) {
		t.Errorf(wantResult, got)
	}
}

// At-least-once delivery: a repeated CALL is answered once (OCPP-J 1.6
// section 4.1.4: a message ID is used once per connection).
func TestFrame_RepeatedCall(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)
	fix.frame(t, heartbeatCall)
	fix.frame(t, heartbeatCall)

	if *fix.handled != oneFrame || len(fix.sent.all()) != oneFrame {
		t.Errorf("handled %d, sent %v; want one answer", *fix.handled,
			fix.sent.all())
	}
}

// A session lost in a restart is started again from the frame.
func TestFrame_WithoutSession(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)

	err := fix.runner.Closed(context.Background(), conn(firstConn))
	if err != nil {
		t.Fatalf("Closed: %v", err)
	}

	fix.frame(t, heartbeatCall)

	if len(fix.sent.all()) != oneFrame {
		t.Errorf(wantResult, fix.sent.all())
	}
}

func TestFrame_OfReplacedConnection(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)

	err := fix.runner.Open(context.Background(), conn(newerConn))
	if err != nil {
		t.Fatalf(openFailed, err)
	}

	err = fix.runner.Frame(context.Background(), conn(firstConn),
		[]byte(heartbeatCall), time.Now())
	if !errors.Is(err, ErrOffline) {
		t.Errorf("Frame: %v, want ErrOffline", err)
	}
}

// OCPP-J 1.6 section 4.1.3: a message with an unknown MessageTypeId is
// ignored. A frame that is no OCPP-J message is dropped and reported.
func TestFrame_NotACall(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)
	fix.frame(t, `[5,"19223201",{}]`)

	err := fix.runner.Frame(context.Background(), conn(firstConn),
		[]byte(`not json`), time.Now())
	if !errors.Is(err, ErrMalformed) {
		t.Errorf(wantMalformed, err)
	}

	if len(fix.sent.all()) != noFrames {
		t.Errorf(wantNothing, fix.sent.all())
	}
}

// OCPP-J 1.6 section 4.2.3: a CALL that breaks the message format, but
// whose UniqueId can be read, gets a CALLERROR with the same UniqueId.
func TestFrame_MalformedCall(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)

	err := fix.runner.Frame(context.Background(), conn(firstConn),
		[]byte(`[2,"19223201","Heartbeat"]`), time.Now())
	if !errors.Is(err, ErrMalformed) {
		t.Errorf(wantMalformed, err)
	}

	want := []string{`[4,"19223201","FormationViolation","",{}]`}
	if got := fix.sent.all(); !slices.Equal(got, want) {
		t.Errorf("sent %v, want %v", got, want)
	}
}

// OCPP-J 1.6 section 4.2.3: a CALLERROR answers a CALL only.
func TestFrame_MalformedResult(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)

	err := fix.runner.Frame(context.Background(), conn(firstConn),
		[]byte(`[3,"19223201"]`), time.Now())
	if !errors.Is(err, ErrMalformed) {
		t.Errorf(wantMalformed, err)
	}

	if len(fix.sent.all()) != noFrames {
		t.Errorf(wantNothing, fix.sent.all())
	}
}

// A CALLERROR that cannot be sent is reported with the malformed frame.
func TestFrame_MalformedCallSendFails(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)
	fix.sent.failSend(errBroken)

	err := fix.runner.Frame(context.Background(), conn(firstConn),
		[]byte(`[2,"19223201","Heartbeat"]`), time.Now())
	if !errors.Is(err, ErrMalformed) || !errors.Is(err, errBroken) {
		t.Errorf("Frame: %v, want ErrMalformed and errBroken", err)
	}
}

// The Answered hook sees each answer to a CALL of the Central System once,
// before the caller gets it.
func TestCall_AnsweredHook(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)

	var seen []string

	fix.runner.config.Answered = func(
		_ context.Context,
		station chargepoint.Identity,
		call ocppcore.PendingCall,
		message ocpp16j.Message,
	) error {
		seen = append(seen, string(station), call.Action,
			message.UniqueId().String())

		return nil
	}

	result := fix.callAsync(
		newCall(t, resetId, ocpp16j.ActionReset, resetPayload),
	)
	fix.sent.waitFor(t, oneFrame)
	fix.frame(t, resetResult)
	fix.frame(t, resetResult)

	<-result

	if want := []string{identity, "Reset", resetId}; !slices.Equal(seen, want) {
		t.Errorf("Answered saw %v, want %v", seen, want)
	}
}

// When the Answered hook fails, the answer is not taken, so its next
// delivery is handled again.
func TestCall_AnsweredHookFails(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)
	hookErr := errBroken
	fix.runner.config.Answered = func(
		context.Context, chargepoint.Identity, ocppcore.PendingCall,
		ocpp16j.Message,
	) error {
		return hookErr
	}

	result := fix.callAsync(
		newCall(t, resetId, ocpp16j.ActionReset, resetPayload),
	)
	fix.sent.waitFor(t, oneFrame)

	err := fix.runner.Frame(context.Background(), conn(firstConn),
		[]byte(resetResult), time.Now())
	if !errors.Is(err, errBroken) {
		t.Errorf(wantBroken, err)
	}

	hookErr = nil

	fix.frame(t, resetResult)

	if got := <-result; got.err != nil {
		t.Errorf("Call: %v", got.err)
	}
}

// A fault of the Central System still sends the answer, then reports.
func TestFrame_HandleFails(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)
	fix.runner.config.Handle = answerHeartbeat(fix.handled, errBroken)

	err := fix.runner.Frame(context.Background(), conn(firstConn),
		[]byte(heartbeatCall), time.Now())
	if !errors.Is(err, errBroken) {
		t.Errorf(wantBroken, err)
	}

	if len(fix.sent.all()) != oneFrame {
		t.Errorf("sent %v, want the answer", fix.sent.all())
	}
}

// The Central System sends a CALL and gets the Charge Point's answer.
func TestCall_Answered(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)
	result := fix.callAsync(
		newCall(t, resetId, ocpp16j.ActionReset, resetPayload),
	)

	sent := fix.sent.waitFor(t, oneFrame)
	if sent[firstFrame] != `[2,"reset-1","Reset",{"type":"Hard"}]` {
		t.Errorf("sent %s", sent[firstFrame])
	}

	fix.frame(t, resetResult)

	got := <-result
	if got.err != nil || got.message.UniqueId().String() != resetId {
		t.Errorf("Call: %v, %v", got.message, got.err)
	}
}

// OCPP-J 1.6 section 4.1.1: one CALL of the Central System on the wire at
// a time; the next waits for the answer to the first.
func TestCall_OneInFlight(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)
	reset := fix.callAsync(
		newCall(t, resetId, ocpp16j.ActionReset, resetPayload),
	)
	fix.sent.waitFor(t, oneFrame)

	unlock := fix.callAsync(
		newCall(t, unlockId, ocpp16j.ActionUnlockConnector, unlockPayload),
	)

	time.Sleep(shortWait)

	if len(fix.sent.all()) != oneFrame {
		t.Fatalf("sent %v, want the second CALL held back", fix.sent.all())
	}

	fix.frame(t, resetResult)
	fix.sent.waitFor(t, twoFrames)
	fix.frame(t, unlockResult)

	for _, result := range []<-chan answer{reset, unlock} {
		got := <-result
		if got.err != nil {
			t.Errorf("Call: %v", got.err)
		}
	}
}

func TestCall_Offline(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)

	_, err := fix.runner.Call(
		context.Background(),
		chargepoint.Identity("CP999"),
		newCall(t, resetId, ocpp16j.ActionReset, resetPayload),
	)
	if !errors.Is(err, ErrOffline) {
		t.Errorf("Call: %v, want ErrOffline", err)
	}
}

func TestCall_ClosedWhileWaiting(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)
	result := fix.callAsync(
		newCall(t, resetId, ocpp16j.ActionReset, resetPayload),
	)
	fix.sent.waitFor(t, oneFrame)

	err := fix.runner.Closed(context.Background(), conn(firstConn))
	if err != nil {
		t.Fatalf("Closed: %v", err)
	}

	got := <-result
	if !errors.Is(got.err, ErrOffline) {
		t.Errorf("Call: %v, want ErrOffline", got.err)
	}
}

// OCPP-J 1.6 section 4.1.1: a CALL that gets no answer times out. A late
// answer is dropped.
func TestCall_NoAnswer(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, shortWait)

	_, err := fix.runner.Call(context.Background(), chargePoint,
		newCall(t, resetId, ocpp16j.ActionReset, resetPayload))
	if !errors.Is(err, ErrNoAnswer) {
		t.Errorf("Call: %v, want ErrNoAnswer", err)
	}

	fix.frame(t, resetResult)
}

func TestCall_CanceledContext(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)

	ctx, cancel := context.WithTimeout(context.Background(), shortWait)
	defer cancel()

	_, err := fix.runner.Call(ctx, chargePoint,
		newCall(t, resetId, ocpp16j.ActionReset, resetPayload))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Call: %v, want the error of ctx", err)
	}
}

func TestCall_Lock(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, shortWait)

	var locked, unlocked int

	fix.runner.config.Lock = func(
		context.Context, string,
	) (func(context.Context) error, error) {
		locked++

		return func(context.Context) error {
			unlocked++

			return nil
		}, nil
	}

	_, _ = fix.runner.Call(context.Background(), chargePoint,
		newCall(t, resetId, ocpp16j.ActionReset, resetPayload))

	// Once to send the CALL, and once to give it up.
	if locked != twoFrames || unlocked != twoFrames {
		t.Errorf("locked %d, unlocked %d; want twice each", locked, unlocked)
	}

	fix.runner.config.Lock = func(
		context.Context, string,
	) (func(context.Context) error, error) {
		return nil, errBroken
	}

	_, err := fix.runner.Call(context.Background(), chargePoint,
		newCall(t, unlockId, ocpp16j.ActionUnlockConnector, unlockPayload))
	if !errors.Is(err, errBroken) {
		t.Errorf("Call: %v, want the lock error", err)
	}
}

func TestCall_SendFails(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)
	fix.sent.err = errBroken

	_, err := fix.runner.Call(context.Background(), chargePoint,
		newCall(t, resetId, ocpp16j.ActionReset, resetPayload))
	if !errors.Is(err, errBroken) {
		t.Errorf("Call: %v, want errBroken", err)
	}
}

// A second Open of the same connection keeps its session.
// A CALL of the Central System that comes while a CALL of the Charge
// Point is being handled waits for it, so neither saves over the other's
// session: the CALL of the Central System stays in flight until its answer
// comes.
func TestRunner_CallWhileFrameIsHandled(t *testing.T) {
	t.Parallel()

	entered := make(chan struct{})
	release := make(chan struct{})
	fix := newFixture(t, longWait)
	answer := fix.runner.config.Handle
	fix.runner.config.Handle = func(
		ctx context.Context,
		chargePoint chargepoint.Identity,
		call ocpp16j.Call,
		receivedAt time.Time,
	) (ocpp16j.Message, error) {
		close(entered)
		<-release

		return answer(ctx, chargePoint, call, receivedAt)
	}

	framed := make(chan error, oneFrame)

	go func() {
		framed <- fix.runner.Frame(
			context.Background(), conn(firstConn), []byte(heartbeatCall),
			time.Now(),
		)
	}()

	<-entered

	reset := fix.callAsync(
		newCall(t, resetId, ocpp16j.ActionReset, resetPayload),
	)

	time.Sleep(shortWait)
	close(release)

	err := <-framed
	if err != nil {
		t.Fatalf("Frame: %v", err)
	}

	fix.sent.waitFor(t, twoFrames)
	fix.frame(t, resetResult)

	got := <-reset
	if got.err != nil {
		t.Fatalf("Call: %v; sent %v", got.err, fix.sent.all())
	}
}

// Handle that returns no message leaves the CALL untaken, so its next
// delivery is handled again.
func TestFrame_HandleWithoutReply(t *testing.T) {
	t.Parallel()

	sent := &sentFrames{frames: nil, err: nil, mu: sync.Mutex{}}
	runner := New(Config{
		Store:  new(ocppcore.MemoryStore),
		Sender: sent,
		Handle: func(
			context.Context, chargepoint.Identity, ocpp16j.Call, time.Time,
		) (ocpp16j.Message, error) {
			return nil, errBroken
		},
		Answered: nil,
		Lock:     nil,
		Timeout:  longWait,
		Now:      nil,
	})

	err := runner.Frame(
		context.Background(), conn(firstConn), []byte(heartbeatCall),
		time.Now(),
	)
	if !errors.Is(err, errBroken) || !errors.Is(err, errNoReply) {
		t.Errorf("Frame: %v, want %v and %v", err, errBroken, errNoReply)
	}

	if len(sent.all()) != noFrames {
		t.Errorf(wantNothing, sent.all())
	}
}

func TestOpen_Repeated(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)
	reset := fix.callAsync(
		newCall(t, resetId, ocpp16j.ActionReset, resetPayload),
	)
	fix.sent.waitFor(t, oneFrame)

	err := fix.runner.Open(context.Background(), conn(firstConn))
	if err != nil {
		t.Fatalf(openFailed, err)
	}

	fix.frame(t, resetResult)

	got := <-reset
	if got.err != nil {
		t.Errorf("Call: %v, want the answer", got.err)
	}
}

// failSend makes every later Send fail with err, or work when err is nil.
func (s *sentFrames) failSend(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.err = err
}

// The process saved the session and could not write the answer. The
// repeated CALL is handled once, and its answer still reaches the Charge
// Point.
func TestFrame_RepeatSendsLostAnswer(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)
	fix.sent.failSend(errBroken)

	err := fix.runner.Frame(context.Background(), conn(firstConn),
		[]byte(heartbeatCall), time.Now())
	if !errors.Is(err, errBroken) {
		t.Fatalf(wantBroken, err)
	}

	fix.sent.failSend(nil)
	fix.frame(t, heartbeatCall)
	fix.frame(t, heartbeatCall)

	if got := fix.sent.all(); !slices.Equal(got, []string{heartbeatResult}) {
		t.Errorf("sent %v, want the CALLRESULT once", got)
	}

	if *fix.handled != oneFrame {
		t.Errorf("handled %d times, want once", *fix.handled)
	}
}

// failingSaves is a session store whose Save fails once saves are used up.
type failingSaves struct {
	ocppcore.MemoryStore

	saves int
}

func (f *failingSaves) Save(
	ctx context.Context,
	current ocppcore.Session,
	taken ...ocppcore.MessageKey,
) error {
	if f.saves == noFrames {
		return errBroken
	}

	f.saves--

	//nolint:wrapcheck // a test double
	return f.MemoryStore.Save(ctx, current, taken...)
}

// Frame reports that it could not record the answer as written, so the
// frame is delivered again.
func TestFrame_SaveAfterWriteFails(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)
	// Open and the first save of the frame work; the second does not.
	fix.runner.config.Store = &failingSaves{
		MemoryStore: ocppcore.MemoryStore{}, saves: oneFrame,
	}

	err := fix.runner.Frame(context.Background(), conn(firstConn),
		[]byte(heartbeatCall), time.Now())
	if !errors.Is(err, errBroken) {
		t.Errorf(wantBroken, err)
	}

	if got := fix.sent.all(); !slices.Equal(got, []string{heartbeatResult}) {
		t.Errorf(wantResult, got)
	}
}

// A caller that gives up takes its queued CALL back: the Charge Point must
// not act on a command that nobody waits for.
func TestCall_CanceledWhileQueued(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)
	reset := fix.callAsync(
		newCall(t, resetId, ocpp16j.ActionReset, resetPayload),
	)
	fix.sent.waitFor(t, oneFrame)

	ctx, cancel := context.WithTimeout(context.Background(), shortWait)
	defer cancel()

	_, err := fix.runner.Call(ctx, chargePoint,
		newCall(t, unlockId, ocpp16j.ActionUnlockConnector, unlockPayload))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Call: %v, want the error of the context", err)
	}

	fix.frame(t, resetResult)
	<-reset

	if got := fix.sent.all(); len(got) != oneFrame {
		t.Errorf("sent %v, want only the Reset", got)
	}
}

// Call reports that it could not take the queued CALL back.
func TestCall_CancelFails(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)
	reset := fix.callAsync(
		newCall(t, resetId, ocpp16j.ActionReset, resetPayload),
	)
	fix.sent.waitFor(t, oneFrame)

	locks := noFrames
	fix.runner.config.Lock = func(
		context.Context, string,
	) (func(context.Context) error, error) {
		locks++
		if locks > oneFrame {
			return nil, errBroken
		}

		return func(context.Context) error { return nil }, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), shortWait)
	defer cancel()

	_, err := fix.runner.Call(ctx, chargePoint,
		newCall(t, unlockId, ocpp16j.ActionUnlockConnector, unlockPayload))
	if !errors.Is(err, context.DeadlineExceeded) ||
		!errors.Is(err, errBroken) {
		t.Errorf("Call: %v, want both faults", err)
	}

	fix.frame(t, resetResult)
	<-reset
}
