package events

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/evcorehq/ocpp/internal/fault"
	pb "github.com/evcorehq/ocppapi/events"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	// pollInterval is how often a stream looks for new events once it has
	// sent every one.
	//
	// Proposal: a poll, not a signal of the store, so that a stream sees the
	// events that every instance of the engine saves.
	pollInterval = 250 * time.Millisecond
	// batchSize is the most events that a stream reads at once.
	batchSize = 100
)

// ErrInvalidEventId is the error a [Log] returns when an event id is not one
// that it gave. The server answers InvalidArgument.
var ErrInvalidEventId = errors.New("events: invalid event id")

// Log reads the events that the store saved, in the order it saved them. The
// core implements it on the outbox of its store.
type Log interface {
	// After returns the first events after the event with the given id, and
	// no more than limit. An empty id starts with the oldest event. It
	// returns no events, and no error, when there is none yet.
	//
	// Each event has its id. An event must never appear before one that
	// After has already returned: the subscriber would miss it.
	//
	// The error must be, or wrap, ErrInvalidEventId when the log never gave
	// eventId. Any other error ends the stream with Unavailable, and the
	// CSMS subscribes again.
	After(ctx context.Context, eventId string, limit int) ([]*pb.Event, error)
}

// Server is the EventsService: the events of the stations of every OCPP
// version.
//
// A Server is safe for concurrent use when its Log is.
type Server struct {
	pb.UnimplementedEventsServiceServer

	log Log
}

// NewServer returns a Server that sends the events of log. Register it with
// pb.RegisterEventsServiceServer.
func NewServer(log Log) *Server {
	return &Server{
		UnimplementedEventsServiceServer: pb.UnimplementedEventsServiceServer{},
		log:                              log,
	}
}

// Subscribe streams every event after request.after_event_id, then each new
// event, until the CSMS cancels the stream or the log fails.
func (s *Server) Subscribe(
	request *pb.SubscribeRequest,
	stream grpc.ServerStreamingServer[pb.SubscribeResponse],
) error {
	var err error

	last := request.GetAfterEventId()

	for err == nil {
		last, err = s.sendAfter(stream, last)
	}

	return err
}

// sendAfter sends the next events after last, and returns the id of the last
// event it sent. When it has sent every event, it waits for the poll
// interval.
func (s *Server) sendAfter(
	stream grpc.ServerStreamingServer[pb.SubscribeResponse],
	last string,
) (string, error) {
	ctx := stream.Context()

	batch, err := s.log.After(ctx, last, batchSize)
	if err != nil {
		return last, failure(ctx, err)
	}

	last, err = send(stream, batch, last)
	if err != nil || len(batch) == batchSize {
		return last, err
	}

	return last, wait(ctx)
}

// send writes the events of batch, and returns the id of the last one, or
// last when batch is empty.
func send(
	stream grpc.ServerStreamingServer[pb.SubscribeResponse],
	batch []*pb.Event,
	last string,
) (string, error) {
	for _, event := range batch {
		err := stream.Send(&pb.SubscribeResponse{Event: event})
		if err != nil {
			return last, fmt.Errorf("events: send: %w", err)
		}

		last = event.GetEventId()
	}

	return last, nil
}

// wait returns after the poll interval, or with the status of ctx when ctx
// ends first.
func wait(ctx context.Context) error {
	timer := time.NewTimer(pollInterval)
	defer timer.Stop()

	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return status.FromContextError(ctx.Err()).Err()
	}
}

// failure returns the gRPC status of an error of the log.
func failure(ctx context.Context, err error) error {
	switch {
	case ctx.Err() != nil:
		return status.FromContextError(ctx.Err()).Err()
	case errors.Is(err, ErrInvalidEventId):
		return status.Error(codes.InvalidArgument, err.Error())
	default:
		return fault.New(err, codes.Unavailable, "the event log is away")
	}
}
