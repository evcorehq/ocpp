//go:build !unit && !integration

package events_test

import (
	"context"
	"errors"
	"net"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/evcorehq/ocpp/grpc16/events"
	domain "github.com/evcorehq/ocpp16/events"
	pb "github.com/evcorehq/ocppapi/ocpp16/events"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

const (
	bufferSize = 1 << 20
	noEvents   = 0
	oneEvent   = 1
	// manyEvents is more than the server reads at once.
	manyEvents = 250
	testLimit  = 10 * time.Second
)

var errBroken = errors.New("broken")

// memoryLog gives the events 1 to count.
type memoryLog struct {
	err   error
	count int
	mu    sync.Mutex
}

func (l *memoryLog) After(
	_ context.Context, eventId string, limit int,
) ([]*pb.Event, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.err != nil {
		return nil, l.err
	}

	last := noEvents

	if eventId != "" {
		parsed, err := strconv.Atoi(eventId)
		if err != nil {
			return nil, errors.Join(events.ErrInvalidEventId, err)
		}

		last = parsed
	}

	var found []*pb.Event

	for id := last + oneEvent; id <= l.count && len(found) < limit; id++ {
		//nolint:exhaustruct_v5 // the id is what the test needs
		found = append(found, &pb.Event{EventId: strconv.Itoa(id)})
	}

	return found, nil
}

func (l *memoryLog) add(count int) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.count += count
}

// subscribe serves log on an in-memory connection and subscribes to it.
func subscribe(
	t *testing.T,
	log events.Log,
	afterEventId string,
) grpc.ServerStreamingClient[pb.SubscribeResponse] {
	t.Helper()

	listener := bufconn.Listen(bufferSize)
	server := grpc.NewServer()
	pb.RegisterEventsServiceServer(server, events.NewServer(log))

	go func() { _ = server.Serve(listener) }()

	t.Cleanup(server.Stop)

	conn, err := grpc.NewClient(
		"passthrough:///bufnet",
		grpc.WithContextDialer(
			func(ctx context.Context, _ string) (net.Conn, error) {
				return listener.DialContext(ctx)
			},
		),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	ctx, cancel := context.WithTimeout(t.Context(), testLimit)
	t.Cleanup(cancel)

	stream, err := pb.NewEventsServiceClient(conn).Subscribe(
		ctx, &pb.SubscribeRequest{AfterEventId: afterEventId},
	)
	if err != nil {
		t.Fatal(err)
	}

	return stream
}

// wantEvents receives the events first to last, in order.
func wantEvents(
	t *testing.T,
	stream grpc.ServerStreamingClient[pb.SubscribeResponse],
	first, last int,
) {
	t.Helper()

	for want := first; want <= last; want++ {
		response, err := stream.Recv()
		if err != nil {
			t.Fatalf("Recv: %v, want event %d", err, want)
		}

		if got := response.GetEvent().GetEventId(); got != strconv.Itoa(want) {
			t.Fatalf("event %s, want %d", got, want)
		}
	}
}

// A new subscriber gets every kept event in order, then each new one.
func TestSubscribe(t *testing.T) {
	t.Parallel()

	log := &memoryLog{err: nil, count: manyEvents, mu: sync.Mutex{}}
	stream := subscribe(t, log, "")

	wantEvents(t, stream, oneEvent, manyEvents)

	log.add(oneEvent)
	wantEvents(t, stream, manyEvents+oneEvent, manyEvents+oneEvent)
}

// A CSMS that comes back goes on after the last event it handled.
func TestSubscribe_AfterEvent(t *testing.T) {
	t.Parallel()

	log := &memoryLog{err: nil, count: manyEvents, mu: sync.Mutex{}}
	stream := subscribe(t, log, strconv.Itoa(manyEvents-oneEvent))

	wantEvents(t, stream, manyEvents, manyEvents)
}

func TestSubscribe_Fails(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		log   *memoryLog
		name  string
		after string
		want  codes.Code
	}{
		{
			name:  "unknown event id",
			log:   &memoryLog{err: nil, count: noEvents, mu: sync.Mutex{}},
			after: "not an id",
			want:  codes.InvalidArgument,
		},
		{
			name: "broken log",
			log: &memoryLog{
				err: errBroken, count: noEvents, mu: sync.Mutex{},
			},
			after: "",
			want:  codes.Unavailable,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, err := subscribe(t, test.log, test.after).Recv()
			if status.Code(err) != test.want {
				t.Errorf("Recv: %v, want %s", err, test.want)
			}
		})
	}
}

// localStream is the server end of a stream that no network carries.
type localStream struct {
	grpc.ServerStream

	ctx     context.Context //nolint:containedctx // a test double
	sendErr error
}

func (s localStream) Context() context.Context { return s.ctx }

func (s localStream) Send(*pb.SubscribeResponse) error { return s.sendErr }

// The stream ends as soon as the CSMS goes away.
func TestSubscribe_Ends(t *testing.T) {
	t.Parallel()

	ended, cancel := context.WithCancel(t.Context())
	cancel()

	request := &pb.SubscribeRequest{AfterEventId: ""}

	for name, log := range map[string]*memoryLog{
		"while it waits": {err: nil, count: noEvents, mu: sync.Mutex{}},
		"while it reads": {
			err: context.Canceled, count: noEvents, mu: sync.Mutex{},
		},
	} {
		err := events.NewServer(log).Subscribe(request, localStream{
			ServerStream: nil, ctx: ended, sendErr: nil,
		})
		if status.Code(err) != codes.Canceled {
			t.Errorf("%s: %v, want Canceled", name, err)
		}
	}

	log := &memoryLog{err: nil, count: oneEvent, mu: sync.Mutex{}}

	err := events.NewServer(log).Subscribe(request, localStream{
		ServerStream: nil, ctx: t.Context(), sendErr: errBroken,
	})
	if !errors.Is(err, errBroken) {
		t.Errorf("Subscribe: %v, want the send error", err)
	}
}

type otherEvent struct{}

func (otherEvent) EventName() string { return "Other" }

func TestNewEvent_Unknown(t *testing.T) {
	t.Parallel()

	_, err := events.NewEvent(domain.Record{
		Event: otherEvent{}, ReceivedAt: time.Now(),
	})
	if !errors.Is(err, events.ErrUnknownEvent) {
		t.Errorf("NewEvent = %v, want ErrUnknownEvent", err)
	}
}
