//go:build !unit && !integration

package link

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/evcorehq/ocppapi/gateway"
	"github.com/evcorehq/ocppcore/registry"
	"github.com/evcorehq/ocppqueue"
	"google.golang.org/protobuf/proto"
)

// command stands for the work of a session.
const command = "command"

// threeMessages is what some tests put on the queue.
const threeMessages = 3

// workers is how many goroutines one instance of the tests runs.
const workers = 2

// run runs a core instance: hub, and the replies to it. The returned function
// stops both, so that the test can look at what they did.
func (fix fixture) run(t *testing.T, hub *Hub) func() {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, workers)

	go func() { done <- hub.Run(ctx, nil) }()
	go func() { done <- fix.server.Replies.Run(ctx) }()

	return func() {
		cancel()

		for range workers {
			err := <-done
			if !errors.Is(err, context.Canceled) {
				t.Errorf("Run: %v, want context.Canceled", err)
			}
		}
	}
}

// secondInstance returns the fixture of another core instance: it shares the
// stores and the queue with fix, and has its own replies.
func (fix fixture) secondInstance(t *testing.T) fixture {
	t.Helper()

	other := newFixture(t)
	other.broker = fix.broker
	other.queue.Queue = fix.broker.Open()
	other.server.Replies = NewReplies(other.queue)
	other.server.Registry = fix.server.Registry
	other.server.Routes = fix.server.Routes

	return other
}

// takeAll makes hub take the messages that wait, and returns the errors.
func (fix fixture) takeAll(t *testing.T, count int) []Failure {
	t.Helper()

	var failures []Failure

	for range count {
		delivery, err := fix.hub.receive(t.Context())
		if err != nil {
			t.Fatalf("receive: %v", err)
		}

		done := fix.hub.take(t.Context(), delivery,
			func(_ context.Context, failure Failure) {
				failures = append(failures, failure)
			},
		)
		if done {
			continue
		}

		release(t.Context(), delivery, func(_ context.Context, fault Failure) {
			t.Errorf("Release: %v", fault.Err)
		})
	}

	return failures
}

// wantTaken makes the hub take the messages that wait, without a failure.
func (fix fixture) wantTaken(t *testing.T, count int) {
	t.Helper()

	failures := fix.takeAll(t, count)
	if failures != nil {
		t.Errorf("failures = %v, want none", failures)
	}
}

// wantFailure makes the hub take one message, which fails with want.
func (fix fixture) wantFailure(t *testing.T, want error) {
	t.Helper()

	failures := fix.takeAll(t, oneMessage)
	if len(failures) != oneMessage || !errors.Is(failures[first].Err, want) {
		t.Errorf("failures = %v, want %v", failures, want)
	}
}

// Work that one instance posts reaches the engine of another instance, in the
// order of the messages of the station.
func TestPost(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	other := fix.secondInstance(t)

	var got []string

	other.server.Work = func(
		_ context.Context, stationID string, body []byte,
	) error {
		got = append(got, stationID+" "+string(body))

		other.wantMethods(t, opened+firstConn)

		return nil
	}

	publishTo(t, fix, connectMsg(station, firstConn, gatewayA, ocpp16))

	err := fix.server.Post(t.Context(), station, []byte(command))
	if err != nil {
		t.Fatalf("Post: %v", err)
	}

	publishTo(t, fix, closedMsg(firstConn, gatewayA))

	other.wantTaken(t, threeMessages)

	if len(got) != oneMessage || got[first] != station+" "+command {
		t.Errorf("work = %q, want the command once", got)
	}

	other.wantMethods(t, opened+firstConn, closed+firstConn)
}

// Work that fails comes again before the next message of the station.
func TestPost_Fails(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	calls := noMessages
	fix.server.Work = func(context.Context, string, []byte) error {
		calls++
		if calls == oneMessage {
			return errBroken
		}

		return nil
	}

	err := fix.server.Post(t.Context(), station, []byte(command))
	if err != nil {
		t.Fatalf("Post: %v", err)
	}

	failures := fix.takeAll(t, reports)
	if len(failures) != oneMessage ||
		!errors.Is(failures[first].Err, errBroken) ||
		failures[first].Operator != gateway.DefaultOperator ||
		failures[first].Conn.StationID != station {
		t.Errorf("failures = %v, want errBroken once", failures)
	}

	fix.queue.publishErr = errBroken

	err = fix.server.Post(t.Context(), station, []byte(command))
	if !errors.Is(err, errBroken) {
		t.Errorf("Post: %v, want errBroken", err)
	}

	err = fix.server.Remove(t.Context(), station)
	if !errors.Is(err, errBroken) {
		t.Errorf("Remove: %v, want errBroken", err)
	}
}

// The instance that asks for a removal gets the result, also when another one
// does the work.
func TestRemove_otherInstance(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	other := fix.secondInstance(t)

	stop := other.run(t, other.hub)
	defer stop()

	stopReplies := fix.runReplies(t)
	defer stopReplies()

	err := fix.server.Remove(t.Context(), station)
	if err != nil {
		t.Errorf("Remove: %v", err)
	}

	err = fix.server.Remove(t.Context(), station)
	if !errors.Is(err, registry.ErrUnknownStation) {
		t.Errorf("second Remove: %v, want ErrUnknownStation", err)
	}
}

// runReplies runs only the replies of an instance.
func (fix fixture) runReplies(t *testing.T) func() {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})

	go func() {
		defer close(done)

		// Run ends with the error of its context.
		_ = fix.server.Replies.Run(ctx)
	}()

	return func() {
		cancel()
		<-done
	}
}

// A removal that fails is not done again: its caller knows of the failure.
func TestRemove_fails(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))
	fix.engine.err = errBroken

	stop := fix.run(t, fix.hub)

	err := fix.server.Remove(t.Context(), station)
	if !errors.Is(err, errRemove) {
		t.Errorf("Remove: %v, want errRemove", err)
	}

	stop()
	fix.wantMethods(t, opened+firstConn, closed+firstConn)
}

// removeWait is long enough to take a removal before its caller gives up.
const removeWait = 10 * quiet

// The reply to a removal is lost. Nobody removes the station again: that would
// tell the caller that there was no such station.
func TestRemove_replyLost(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.server.Replies = NewReplies(
		&brokenQueue{Queue: fix.queue, publishErr: errBroken},
	)

	ctx, giveUp := context.WithTimeout(t.Context(), removeWait)
	defer giveUp()

	result := make(chan error, oneMessage)

	go func() { result <- fix.server.Remove(ctx, station) }()

	fix.wantFailure(t, errBroken)

	err := <-result
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Remove: %v, want context.DeadlineExceeded", err)
	}

	_, err = fix.registry.Station(t.Context(), station)
	if !errors.Is(err, registry.ErrUnknownStation) {
		t.Errorf("Station: %v, want ErrUnknownStation", err)
	}

	fix.nothingWaits(t)
}

// nothingWaits checks that the queue has no message for the core.
func (fix fixture) nothingWaits(t *testing.T) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), quiet)
	defer cancel()

	_, err := fix.hub.receive(ctx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a message waits, or: %v", err)
	}
}

// A reply can come twice. The second one finds nobody and blocks nothing.
func TestReplies_twice(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	replies := fix.server.Replies
	address, received, forget := replies.Expect()

	defer forget()

	for range reports {
		err := replies.Reply(t.Context(), address, []byte(removed))
		if err != nil {
			t.Fatalf("Reply: %v", err)
		}
	}

	next, last, forgetNext := replies.Expect()
	defer forgetNext()

	err := replies.Reply(t.Context(), next, []byte(removed))
	if err != nil {
		t.Fatalf("Reply: %v", err)
	}

	stop := fix.runReplies(t)
	defer stop()

	// Nobody reads received before the last reply is there.
	select {
	case <-last:
		<-received
	case <-time.After(longest):
		t.Error("the reply after a repeated one did not come")
	}
}

// Remove does not wait longer than its caller.
func TestRemove_nobodyWorks(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)

	ctx, cancel := context.WithTimeout(t.Context(), quiet)
	defer cancel()

	err := fix.server.Remove(ctx, station)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Remove: %v, want context.DeadlineExceeded", err)
	}
}

// The gateway node learns that a Frame is handled, after what the engine sent
// and also when nobody could use the Frame.
func TestTake_FrameHandled(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.handle(t, connectMsg(station, firstConn, gatewayA, ocpp16))
	wantAccepted(t, fix.next(t, gatewayA), ocpp16)

	publishTo(t, fix, frameMsg(station, firstConn, gatewayA))
	fix.wantHandled(t)

	publishTo(t, fix,
		of(unknownOperator, frameMsg(station, firstConn, gatewayA)))
	fix.wantHandled(t, firstConn)
}

// wantHandled takes one message, and checks that the core closes the
// connections and then tells the node that the Frame is handled.
func (fix fixture) wantHandled(t *testing.T, closing ...string) {
	t.Helper()

	fix.wantTaken(t, oneMessage)

	for _, connID := range closing {
		wantClose(t, fix.next(t, gatewayA), connID)
	}

	if got := fix.next(t, gatewayA).GetFrameHandled(); got.GetNumber() !=
		frameNumber {
		t.Errorf("FrameHandled = %v, want number %d", got, frameNumber)
	}
}

// A Frame is handled only when the gateway node was told, so it comes again
// when the queue refused that message.
func TestTake_FrameHandledFails(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	publishTo(t, fix, frameMsg(station, firstConn, gatewayA))

	fix.queue.publishErr = errBroken

	fix.wantFailure(t, errBroken)

	fix.queue.publishErr = nil

	fix.wantTaken(t, oneMessage)
}

// publishInput puts a CoreInput on the queue as a message of the station.
func (fix fixture) publishInput(t *testing.T, input *gateway.CoreInput) {
	t.Helper()

	body, err := proto.Marshal(input)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}

	publishBody(t, fix, body)
}

// heartbeatOf returns the heartbeat of gatewayA with the boot id.
func heartbeatOf(boot string) *gateway.CoreInput {
	return &gateway.CoreInput{Body: &gateway.CoreInput_NodeHeartbeat{
		NodeHeartbeat: &gateway.NodeHeartbeat{
			GatewayId: gatewayA, BootId: boot,
		},
	}}
}

// The core keeps the last heartbeat of each gateway node.
func TestTake_Heartbeat(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.publishInput(t, heartbeatOf(bootID))
	fix.wantTaken(t, oneMessage)

	nodes, err := fix.nodes.Nodes(t.Context())
	if err != nil || len(nodes) != oneMessage ||
		nodes[first].ID != gatewayA || nodes[first].BootID != bootID {
		t.Errorf("nodes = %v, %v; want gateway-a", nodes, err)
	}
}

// A message that breaks the contract is dropped, and so is the work for an
// operator that is gone.
func TestTake_Dropped(t *testing.T) {
	t.Parallel()

	workOf := func(body string) *gateway.CoreInput {
		return &gateway.CoreInput{Body: &gateway.CoreInput_CoreMessage{
			CoreMessage: []byte(body),
		}}
	}

	for name, test := range map[string]struct {
		input *gateway.CoreInput
		want  error
	}{
		"heartbeat without a boot id": {
			input: heartbeatOf(""), want: ErrBadMessage,
		},
		"no body":       {input: new(gateway.CoreInput), want: ErrBadMessage},
		"work not JSON": {input: workOf("{"), want: ErrBadMessage},
		"work for nobody": {
			input: workOf(`{"operator":"nobody"}`), want: errGivenUp,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fix := newFixture(t)
			fix.publishInput(t, test.input)
			fix.wantFailure(t, test.want)
		})
	}
}

// Forget keeps a node that has sent a heartbeat since.
func TestMemoryNodes_Forget(t *testing.T) {
	t.Parallel()

	var nodes MemoryNodes

	beatErr := nodes.Beat(t.Context(), gatewayA, bootID)

	for _, test := range []struct {
		age  time.Duration
		want int
	}{
		{age: time.Hour, want: oneMessage},
		{age: noMessages, want: noMessages},
	} {
		err := errors.Join(beatErr, nodes.Forget(t.Context(), Node{
			ID: gatewayA, BootID: bootID, Age: test.age,
		}))

		left, nodesErr := nodes.Nodes(t.Context())
		if err != nil || nodesErr != nil || len(left) != test.want {
			t.Errorf("nodes = %v, %v, %v; want %d",
				left, err, nodesErr, test.want)
		}
	}
}

func TestMemoryNodes_CanceledContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	var nodes MemoryNodes

	_, err := nodes.Nodes(ctx)
	for _, err := range []error{
		err, nodes.Beat(ctx, gatewayA, bootID), nodes.Forget(ctx, Node{
			ID: gatewayA, BootID: bootID, Age: time.Hour,
		}),
	} {
		if !errors.Is(err, context.Canceled) {
			t.Errorf("error = %v, want context.Canceled", err)
		}
	}
}

// lostAck is a delivery whose Ack does not reach the queue server, as when the
// connection drops.
type lostAck struct{ ocppqueue.Delivery }

func (lostAck) Ack(context.Context) error { return errBroken }

// A removal without an Ack comes again. Its caller hears nothing before that:
// it could create the station again, and the second delivery would delete the
// new one.
func TestRemove_ackLost(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	t.Cleanup(fix.runReplies(t))

	result := make(chan error, oneMessage)

	go func() { result <- fix.server.Remove(t.Context(), station) }()

	delivery, err := fix.hub.receive(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	fix.hub.take(
		t.Context(), lostAck{delivery}, func(context.Context, Failure) {},
	)

	select {
	case err = <-result:
		t.Fatalf("Remove: %v, before the Ack", err)
	case <-time.After(quiet):
	}

	// The queue gives the work again.
	err = delivery.Release(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	fix.takeAll(t, oneMessage)

	err = <-result
	if !errors.Is(err, registry.ErrUnknownStation) {
		t.Errorf("Remove: %v, want ErrUnknownStation", err)
	}

	fix.nothingWaits(t)
}
