package link

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/evcorehq/ocppapi/gateway"
	"github.com/evcorehq/ocppcore/registry"
	"github.com/evcorehq/ocppgateway/traceparent"
	"github.com/evcorehq/ocppqueue"
	"google.golang.org/protobuf/proto"
)

// removeTimeout is how long [Server.Remove] waits for its turn between the
// messages of the station.
const removeTimeout = 30 * time.Second

// errGivenUp reports work that failed and that nobody does again.
var errGivenUp = errors.New("work given up")

// errNobodyWaits reports a removal that came after its caller gave up.
var errNobodyWaits = errors.New("link: nobody waits for the removal")

// errRemove reports a removal that failed. The instance that did the work has
// logged the reason.
var errRemove = errors.New("link: the station was not removed")

// work is a message from one core instance to all of them, which one of them
// takes in the order of the messages of the station. It travels as the
// core_message of the gateway contract.
type work struct {
	// Operator is the slug of the operator.
	Operator string `json:"operator"`
	// StationID is the identity of the station.
	StationID string `json:"stationId"`
	// Traceparent is the trace of the caller.
	Traceparent string `json:"traceparent,omitempty"`
	// RemoveFor asks to remove the station. It is the address of the reply.
	RemoveFor string `json:"removeFor,omitempty"`
	// Until is when the caller of the removal stops waiting. Zero: an older
	// version posted the work.
	Until time.Time `json:"until,omitzero"`
	// Session is for [Server.Work], when RemoveFor is empty.
	Session []byte `json:"session,omitempty"`
}

// The replies to a removal.
const (
	removed       = "removed"
	removeUnknown = "unknown"
	removeFailed  = "failed"
)

// Post puts session on the queue as work for the station. One core instance
// takes it in the order of the messages of the station, and gives it to its
// [Server.Work]. So a command never overtakes the answer to a CALL of the
// station that is still being handled (OCPP-J section 4.1.1).
func (s *Server) Post(
	ctx context.Context,
	stationID string,
	session []byte,
) error {
	return s.publishWork(ctx, work{
		Operator: s.slug(), StationID: stationID,
		Traceparent: traceparent.FromContext(ctx),
		RemoveFor:   "", Until: time.Time{}, Session: session,
	})
}

// Remove closes the connection of the station and deletes the station from
// the registry, in the order of the messages of the station. What stays of its
// history is the choice of the registry's store: see [registry.Store]. It
// returns an error that wraps [registry.ErrUnknownStation] when there is no
// such station, also when a fault of the queue made it do the removal a second
// time. After an error that wraps [context.DeadlineExceeded], the station may
// be gone. A removal that did not start by then never starts, so a station that
// the caller creates again stays. The clocks of the core instances must agree.
func (s *Server) Remove(ctx context.Context, stationID string) error {
	address, replies, stop := s.Replies.Expect()
	defer stop()

	ctx, cancel := context.WithTimeout(ctx, removeTimeout)
	defer cancel()

	until, _ := ctx.Deadline()

	err := s.publishWork(ctx, work{
		Operator: s.slug(), StationID: stationID,
		Traceparent: traceparent.FromContext(ctx),
		RemoveFor:   address, Until: until, Session: nil,
	})
	if err != nil {
		return err
	}

	select {
	case <-ctx.Done():
		return fmt.Errorf("link: remove: %w", ctx.Err())
	case reply := <-replies:
		return removeResult(stationID, string(reply))
	}
}

// removeResult returns the error that a reply to a removal stands for.
func removeResult(stationID, reply string) error {
	switch reply {
	case removed:
		return nil
	case removeUnknown:
		return fmt.Errorf("link: %q: %w", stationID, registry.ErrUnknownStation)
	default:
		return errRemove
	}
}

func (s *Server) publishWork(ctx context.Context, task work) error {
	encoded, err := json.Marshal(task)
	if err != nil {
		return fmt.Errorf("link: encode work: %w", err)
	}

	body, err := proto.Marshal(&gateway.CoreInput{
		Body: &gateway.CoreInput_CoreMessage{CoreMessage: encoded},
	})
	if err != nil {
		return fmt.Errorf("link: encode work: %w", err)
	}

	err = s.Queue.Publish(ctx, gateway.CoreDestination, ocppqueue.Message{
		Key: gateway.StationKey(task.Operator, task.StationID), Body: body,
	})
	if err != nil {
		return fmt.Errorf("link: post work: %w", err)
	}

	return nil
}

// answer sends the result of a work to its caller.
type answer func(context.Context) error

// noAnswer is the answer of a work whose caller does not wait for one here.
func noAnswer(context.Context) error { return nil }

// do does the work that a core instance posted. Call the answer after the Ack,
// and not without it: then the work comes again. A caller that knew the result
// before that could create the station again, and the second removal would
// delete the new one.
func (s *Server) do(ctx context.Context, task work) (answer, error) {
	if task.RemoveFor == "" {
		return noAnswer, s.Work(ctx, task.StationID, task.Session)
	}

	if !task.Until.IsZero() && time.Now().After(task.Until) {
		return noAnswer, fmt.Errorf(wrapKind, errGivenUp, errNobodyWaits)
	}

	err := s.removeNow(ctx, task.StationID)

	reply := removed

	switch {
	case errors.Is(err, registry.ErrUnknownStation):
		reply, err = removeUnknown, nil
	case err != nil:
		// Nobody does the work again: the caller hears that it failed.
		reply, err = removeFailed, fmt.Errorf(wrapKind, errGivenUp, err)
	default:
	}

	return func(ctx context.Context) error {
		return s.Replies.Reply(ctx, task.RemoveFor, []byte(reply))
	}, err
}

// removeNow closes the connection of the station and deletes the station.
func (s *Server) removeNow(ctx context.Context, stationID string) error {
	conn, err := s.Route(ctx, stationID)

	switch {
	case errors.Is(err, ErrOffline):
	case err != nil:
		return err
	default:
		err = s.shut(
			ctx, conn, Closure{Code: closeNormal, Reason: reasonRemoved},
		)
		if err != nil {
			return err
		}
	}

	err = s.Registry.Delete(ctx, stationID)
	if err != nil {
		return fmt.Errorf(wrapLink, err)
	}

	return nil
}
