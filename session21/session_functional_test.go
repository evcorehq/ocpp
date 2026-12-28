//go:build !unit && !integration

package session21

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/evcorehq/ocpp21j"
	"github.com/evcorehq/ocppcore"
)

// Frames in the layout of Part 4, sections 4.2.1 and 4.2.2, with the
// Payloads of Heartbeat and Reset (Part 2).
const (
	failedCall      = "Call: %v"
	heartbeatCall   = `[2,"19223201","Heartbeat",{}]`
	heartbeatResult = `[3,"19223201",` + heartbeatAnswer + `]`
	resetResult     = `[3,"reset-1",{"status":"Accepted"}]`
	unlockResult    = `[3,"unlock-1",{"status":"Unlocked"}]`
	resetPayload    = `{"type":"Immediate"}`
	unlockPayload   = `{"evseId":1,"connectorId":1}`
	heartbeatAnswer = `{"currentTime":"2013-02-01T20:53:32.486Z"}`
)

// station is the identity as the Command API gives it.
var station = identityOf(identity) //nolint:gochecknoglobals // a constant

// identityOf returns the identity with the given value.
func identityOf(value string) ocpp21j.ChargingStationIdentity {
	made, err := ocpp21j.NewChargingStationIdentity(value)
	if err != nil {
		panic(err)
	}

	return made
}

const (
	identity    = "CS001"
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
	wantSent      = "sent %v, want %v"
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
		_ ocpp21j.ChargingStationIdentity,
		call ocpp21j.Call,
		_ time.Time,
	) (ocpp21j.Message, error) {
		*count++

		result, buildErr := ocpp21j.NewCallResult(
			call.MessageId(), json.RawMessage(heartbeatAnswer),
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
		Store:      new(ocppcore.MemoryStore),
		Sender:     sent,
		Handle:     answerHeartbeat(handled, nil),
		HandleSend: nil,
		Sending:    nil,
		Check:      nil,
		Answered:   nil,
		Lock:       nil,
		Timeout:    timeout,
		Now:        nil,
	})

	err := runner.Open(context.Background(), conn(firstConn))
	if err != nil {
		t.Fatalf(openFailed, err)
	}

	return fixture{runner: runner, sent: sent, handled: handled}
}

func conn(connectionId string) Connection {
	return Connection{Identity: station, ConnectionId: connectionId}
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
	action ocpp21j.Action,
	payload string,
) ocpp21j.Call {
	t.Helper()

	callId, err := ocpp21j.NewMessageId(messageId)
	if err != nil {
		t.Fatalf("NewMessageId: %v", err)
	}

	call, err := ocpp21j.NewCall(callId, action, json.RawMessage(payload))
	if err != nil {
		t.Fatalf("NewCall: %v", err)
	}

	return call
}

// callAsync runs Runner.Call and returns its result on a channel.
func (fix fixture) callAsync(call ocpp21j.Call) <-chan answer {
	result := make(chan answer, oneFrame)

	go func() {
		message, err := fix.runner.Call(context.Background(), station, call)
		result <- answer{message: message, err: err}
	}()

	return result
}

// Part 4, section 4.1.1: the CSMS answers each CALL of the
// Charging Station.
func TestFrame_AnswersCall(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)
	fix.frame(t, heartbeatCall)

	if got := fix.sent.all(); !slices.Equal(got, []string{heartbeatResult}) {
		t.Errorf(wantResult, got)
	}
}

// At-least-once delivery: a repeated CALL is answered once (OCPP 2.1 Part 4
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

// Part 4, section 4.1.3: a message with an unknown MessageTypeId is
// ignored. A frame that is no OCPP-J message is dropped and reported.
func TestFrame_NotACall(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)
	fix.frame(t, `[9,"19223201",{}]`)

	err := fix.runner.Frame(context.Background(), conn(firstConn),
		[]byte(`not json`), time.Now())
	if !errors.Is(err, ErrMalformed) {
		t.Errorf(wantMalformed, err)
	}

	if len(fix.sent.all()) != noFrames {
		t.Errorf(wantNothing, fix.sent.all())
	}
}

// Part 4, section 4.2.3: a CALL that breaks the message format, but
// whose MessageId can be read, gets a CALLERROR with the same MessageId.
func TestFrame_MalformedCall(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)

	err := fix.runner.Frame(context.Background(), conn(firstConn),
		[]byte(`[2,"19223201","Heartbeat"]`), time.Now())
	if !errors.Is(err, ErrMalformed) {
		t.Errorf(wantMalformed, err)
	}

	want := []string{`[4,"19223201","RpcFrameworkError","",{}]`}
	if got := fix.sent.all(); !slices.Equal(got, want) {
		t.Errorf(wantSent, got, want)
	}
}

// Part 4, section 4.2.3: "When also the MessageId cannot be read, the
// CALLERROR SHALL contain "-1" as MessageId."
func TestFrame_UnreadableMessageId(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)

	err := fix.runner.Frame(context.Background(), conn(firstConn),
		[]byte(`[2,7,"Heartbeat",{}]`), time.Now())
	if !errors.Is(err, ErrMalformed) {
		t.Errorf(wantMalformed, err)
	}

	want := []string{`[4,"-1","RpcFrameworkError","",{}]`}
	if got := fix.sent.all(); !slices.Equal(got, want) {
		t.Errorf(wantSent, got, want)
	}
}

// The Sending hook sees a CALL before it is sent, and can stop it.
func TestCall_SendingHook(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)
	fix.runner.config.Sending = func(
		_ context.Context,
		_ ocpp21j.ChargingStationIdentity,
		call ocpp21j.Call,
	) error {
		if call.Action() == ocpp21j.ActionReset {
			return errBroken
		}

		return nil
	}

	_, err := fix.runner.Call(context.Background(), station,
		newCall(t, resetId, ocpp21j.ActionReset, resetPayload))
	if !errors.Is(err, errBroken) || len(fix.sent.all()) != noFrames {
		t.Errorf("Call: %v, sent %v; want errBroken and nothing", err,
			fix.sent.all())
	}

	unlock := fix.callAsync(
		newCall(t, unlockId, ocpp21j.ActionUnlockConnector, unlockPayload),
	)
	fix.sent.waitFor(t, oneFrame)
	fix.frame(t, unlockResult)

	if got := <-unlock; got.err != nil {
		t.Errorf(failedCall, got.err)
	}
}

// Part 4, section 4.2.3: a malformed CALLRESULT gets a CALLRESULTERROR with
// the same MessageId, and none when its MessageId cannot be read. The other
// malformed messages get no answer.
func TestFrame_MalformedNotACall(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		frame string
		want  []string
	}{
		"CALLRESULT": {
			frame: `[3,"19223201"]`,
			want:  []string{`[5,"19223201","RpcFrameworkError","",{}]`},
		},
		"CALLRESULT without a MessageId": {frame: `[3,1,{}]`, want: nil},
		"CALLERROR":                      {frame: `[4,"19223201"]`, want: nil},
		"CALLRESULTERROR":                {frame: `[5,"19223201"]`, want: nil},
		"SEND":                           {frame: `[6,"19223201"]`, want: nil},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			checkMalformed(t, test.frame, test.want)
		})
	}
}

// checkMalformed checks that the Runner reports the frame as malformed, and
// that it sends want.
func checkMalformed(t *testing.T, frame string, want []string) {
	t.Helper()

	fix := newFixture(t, longWait)

	err := fix.runner.Frame(context.Background(), conn(firstConn),
		[]byte(frame), time.Now())
	if !errors.Is(err, ErrMalformed) {
		t.Errorf(wantMalformed, err)
	}

	if got := fix.sent.all(); !slices.Equal(got, want) {
		t.Errorf(wantSent, got, want)
	}
}

// Part 4, section 4.2.4: a SEND gets no answer.
func TestFrame_Send(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)
	fix.frame(t, sendFrame)

	if len(fix.sent.all()) != noFrames {
		t.Errorf(wantNothing, fix.sent.all())
	}
}

// sendFrame is a SEND message (Part 4, section 4.2.4).
const sendFrame = `[6,"19223201","NotifyPeriodicEventStream",{}]`

// taker returns a SendFunc that counts the messages and returns err.
func taker(count *int, err error) SendFunc {
	return func(
		_ context.Context,
		_ ocpp21j.ChargingStationIdentity,
		message ocpp21j.Send,
		_ time.Time,
	) error {
		if message.Action() == ocpp21j.ActionNotifyPeriodicEventStream {
			*count++
		}

		return err
	}
}

// A SEND is taken once, also when it is delivered again and when the SendFunc
// fails, and it never gets an answer.
func TestFrame_SendTakenOnce(t *testing.T) {
	t.Parallel()

	for _, fault := range []error{nil, errBroken} {
		taken := new(int)

		fix := newFixture(t, longWait)
		fix.runner.config.HandleSend = taker(taken, fault)

		err := fix.runner.Frame(context.Background(), conn(firstConn),
			[]byte(sendFrame), time.Now())
		if !errors.Is(err, fault) {
			t.Errorf("Frame: %v, want %v", err, fault)
		}

		fix.frame(t, sendFrame)

		if *taken != oneFrame {
			t.Errorf("taken %d times, want once", *taken)
		}

		if len(fix.sent.all()) != noFrames {
			t.Errorf(wantNothing, fix.sent.all())
		}
	}
}

// A SEND that the store cannot mark as taken is delivered again.
func TestFrame_SendNotSaved(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)
	fix.runner.config.HandleSend = taker(new(int), nil)
	fix.runner.config.Store = &failingSaves{
		MemoryStore: ocppcore.MemoryStore{}, saves: noFrames,
	}

	err := fix.runner.Frame(context.Background(), conn(firstConn),
		[]byte(sendFrame), time.Now())
	if !errors.Is(err, errBroken) {
		t.Errorf(wantBroken, err)
	}
}

// Part 4, section 4.2.3: a CALLRESULTERROR answers a CALLRESULT of the CSMS.
// It is reported, gets no answer, and does not end a CALL of the CSMS with
// the same MessageId.
func TestFrame_CallResultError(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)
	result := fix.callAsync(
		newCall(t, resetId, ocpp21j.ActionReset, resetPayload),
	)
	fix.sent.waitFor(t, oneFrame)

	err := fix.runner.Frame(context.Background(), conn(firstConn),
		[]byte(`[5,"`+resetId+`","FormatViolation","tariff",{}]`), time.Now())
	if !errors.Is(err, ErrResultRefused) {
		t.Errorf("Frame: %v, want ErrResultRefused", err)
	}

	fix.frame(t, resetResult)

	if got := <-result; got.err != nil {
		t.Errorf(failedCall, got.err)
	}

	if got := fix.sent.all(); len(got) != oneFrame {
		t.Errorf("sent %v, want the CALL only", got)
	}
}

// Part 2, Generic Requirements, FR.06: a CALLRESULT whose Payload breaks the
// spec gets a CALLRESULTERROR. The caller gets the CALLRESULT.
func TestCall_InvalidResult(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		check error
		want  string
	}{
		"payload error": {
			check: &ocpp21j.PayloadError{
				Field: "status", Value: "",
				ErrorCode: ocpp21j.ErrorCodeOccurrenceConstraintViolation,
				Rule:      "Required", Section: "",
				Err: ocpp21j.ErrInvalidMessage,
			},
			want: "OccurrenceConstraintViolation",
		},
		"other error": {check: errBroken, want: "FormatViolation"},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			checkInvalidResult(t, test.check, test.want)
		})
	}
}

// checkInvalidResult checks that a CALLRESULT with the fault gets a
// CALLRESULTERROR with the ErrorCode, and that the caller gets it.
func checkInvalidResult(t *testing.T, fault error, code string) {
	t.Helper()

	fix := newFixture(t, longWait)
	fix.runner.config.Check = func(
		ocpp21j.Action, json.RawMessage,
	) error {
		return fault
	}

	result := fix.callAsync(
		newCall(t, resetId, ocpp21j.ActionReset, resetPayload),
	)
	fix.sent.waitFor(t, oneFrame)
	fix.frame(t, resetResult)

	if got := <-result; got.err != nil {
		t.Errorf(failedCall, got.err)
	}

	want := `[5,"` + resetId + `","` + code + `","",{}]`
	if got := fix.sent.all(); !slices.Contains(got, want) {
		t.Errorf("sent %v, want %s", got, want)
	}
}

// The Check hook sees the Action of the CALL and the Payload of its answer. An
// answer without a fault gets nothing.
func TestCall_ValidResult(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)

	var seen []string

	fix.runner.config.Check = func(
		action ocpp21j.Action, payload json.RawMessage,
	) error {
		seen = append(seen, action.String(), string(payload))

		return nil
	}

	result := fix.callAsync(
		newCall(t, resetId, ocpp21j.ActionReset, resetPayload),
	)
	fix.sent.waitFor(t, oneFrame)
	fix.frame(t, resetResult)

	<-result

	want := []string{"Reset", `{"status":"Accepted"}`}
	if !slices.Equal(seen, want) {
		t.Errorf("Check saw %v, want %v", seen, want)
	}

	if got := fix.sent.all(); len(got) != oneFrame {
		t.Errorf("sent %v, want the CALL only", got)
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

// The Answered hook sees each answer to a CALL of the CSMS once,
// before the caller gets it.
func TestCall_AnsweredHook(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)

	var seen []string

	fix.runner.config.Answered = func(
		_ context.Context,
		station ocpp21j.ChargingStationIdentity,
		call ocppcore.PendingCall,
		message ocpp21j.Message,
	) error {
		seen = append(seen, station.Value(), call.Action,
			message.MessageId().String())

		return nil
	}

	result := fix.callAsync(
		newCall(t, resetId, ocpp21j.ActionReset, resetPayload),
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
		context.Context, ocpp21j.ChargingStationIdentity, ocppcore.PendingCall,
		ocpp21j.Message,
	) error {
		return hookErr
	}

	result := fix.callAsync(
		newCall(t, resetId, ocpp21j.ActionReset, resetPayload),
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
		t.Errorf(failedCall, got.err)
	}
}

// A fault of the CSMS still sends the answer, then reports.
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

// The CSMS sends a CALL and gets the Charging Station's answer.
func TestCall_Answered(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)
	result := fix.callAsync(
		newCall(t, resetId, ocpp21j.ActionReset, resetPayload),
	)

	sent := fix.sent.waitFor(t, oneFrame)
	if sent[firstFrame] != `[2,"reset-1","Reset",{"type":"Immediate"}]` {
		t.Errorf("sent %s", sent[firstFrame])
	}

	fix.frame(t, resetResult)

	got := <-result
	if got.err != nil || got.message.MessageId().String() != resetId {
		t.Errorf("Call: %v, %v", got.message, got.err)
	}
}

// Part 4, section 4.1.1: one CALL of the CSMS on the wire at
// a time; the next waits for the answer to the first.
func TestCall_OneInFlight(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)
	reset := fix.callAsync(
		newCall(t, resetId, ocpp21j.ActionReset, resetPayload),
	)
	fix.sent.waitFor(t, oneFrame)

	unlock := fix.callAsync(
		newCall(t, unlockId, ocpp21j.ActionUnlockConnector, unlockPayload),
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
			t.Errorf(failedCall, got.err)
		}
	}
}

func TestCall_Offline(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)

	_, err := fix.runner.Call(
		context.Background(),
		identityOf("CS999"),
		newCall(t, resetId, ocpp21j.ActionReset, resetPayload),
	)
	if !errors.Is(err, ErrOffline) {
		t.Errorf("Call: %v, want ErrOffline", err)
	}
}

func TestCall_ClosedWhileWaiting(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)
	result := fix.callAsync(
		newCall(t, resetId, ocpp21j.ActionReset, resetPayload),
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

// Part 4, section 4.1.1: a CALL that gets no answer times out. A late
// answer is dropped.
func TestCall_NoAnswer(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, shortWait)

	_, err := fix.runner.Call(context.Background(), station,
		newCall(t, resetId, ocpp21j.ActionReset, resetPayload))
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

	_, err := fix.runner.Call(ctx, station,
		newCall(t, resetId, ocpp21j.ActionReset, resetPayload))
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

	_, _ = fix.runner.Call(context.Background(), station,
		newCall(t, resetId, ocpp21j.ActionReset, resetPayload))

	// Once to send the CALL, and once to give it up.
	if locked != twoFrames || unlocked != twoFrames {
		t.Errorf("locked %d, unlocked %d; want twice each", locked, unlocked)
	}

	fix.runner.config.Lock = func(
		context.Context, string,
	) (func(context.Context) error, error) {
		return nil, errBroken
	}

	_, err := fix.runner.Call(context.Background(), station,
		newCall(t, unlockId, ocpp21j.ActionUnlockConnector, unlockPayload))
	if !errors.Is(err, errBroken) {
		t.Errorf("Call: %v, want the lock error", err)
	}
}

func TestCall_SendFails(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)
	fix.sent.err = errBroken

	_, err := fix.runner.Call(context.Background(), station,
		newCall(t, resetId, ocpp21j.ActionReset, resetPayload))
	if !errors.Is(err, errBroken) {
		t.Errorf("Call: %v, want errBroken", err)
	}
}

// A second Open of the same connection keeps its session.
// A CALL of the CSMS that comes while a CALL of the Charge
// Point is being handled waits for it, so neither saves over the other's
// session: the CALL of the CSMS stays in flight until its answer
// comes.
func TestRunner_CallWhileFrameIsHandled(t *testing.T) {
	t.Parallel()

	entered := make(chan struct{})
	release := make(chan struct{})
	fix := newFixture(t, longWait)
	answer := fix.runner.config.Handle
	fix.runner.config.Handle = func(
		ctx context.Context,
		station ocpp21j.ChargingStationIdentity,
		call ocpp21j.Call,
		receivedAt time.Time,
	) (ocpp21j.Message, error) {
		close(entered)
		<-release

		return answer(ctx, station, call, receivedAt)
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
		newCall(t, resetId, ocpp21j.ActionReset, resetPayload),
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
			context.Context, ocpp21j.ChargingStationIdentity,
			ocpp21j.Call, time.Time,
		) (ocpp21j.Message, error) {
			return nil, errBroken
		},
		HandleSend: nil,
		Sending:    nil,
		Check:      nil,
		Answered:   nil,
		Lock:       nil,
		Timeout:    longWait,
		Now:        nil,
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
		newCall(t, resetId, ocpp21j.ActionReset, resetPayload),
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

// A caller that gives up takes its queued CALL back: the Charging Station must
// not act on a command that nobody waits for.
func TestCall_CanceledWhileQueued(t *testing.T) {
	t.Parallel()

	fix := newFixture(t, longWait)
	reset := fix.callAsync(
		newCall(t, resetId, ocpp21j.ActionReset, resetPayload),
	)
	fix.sent.waitFor(t, oneFrame)

	ctx, cancel := context.WithTimeout(context.Background(), shortWait)
	defer cancel()

	_, err := fix.runner.Call(ctx, station,
		newCall(t, unlockId, ocpp21j.ActionUnlockConnector, unlockPayload))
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
		newCall(t, resetId, ocpp21j.ActionReset, resetPayload),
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

	_, err := fix.runner.Call(ctx, station,
		newCall(t, unlockId, ocpp21j.ActionUnlockConnector, unlockPayload))
	if !errors.Is(err, context.DeadlineExceeded) ||
		!errors.Is(err, errBroken) {
		t.Errorf("Call: %v, want both faults", err)
	}

	fix.frame(t, resetResult)
	<-reset
}
