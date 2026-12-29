package events

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/evcorehq/ocpp/grpc201/internal/pbconv"
	domain "github.com/evcorehq/ocpp201/events"
	"github.com/evcorehq/ocppapi/events"
	pb "github.com/evcorehq/ocppapi/ocpp201/events"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// The fields of a body that holds a request and the answer to it.
const (
	fieldRequest  = "request"
	fieldResponse = "response"
	// oneofBody is the oneof of the bodies of an Event.
	oneofBody = "body"
)

// errUnknownEvent reports a domain event that the Events API does not have.
var errUnknownEvent = errors.New("events: unknown event")

// NewEvent returns the record as an event of the API, without an event id:
// the log gives it.
func NewEvent(record domain.Record) (*events.Event, error) {
	body, err := newBody(record.Event)
	if err != nil {
		return nil, err
	}

	return &events.Event{
		EventId:    "",
		StationId:  record.Identity.Value(),
		ReceivedAt: timestamppb.New(record.ReceivedAt),
		Body:       &events.Event_Ocpp201{Ocpp201: body},
	}, nil
}

// newBody returns what happened, in the form of the OCPP version.
func newBody(happened domain.Event) (*pb.Event, error) {
	event := new(pb.Event)

	switch fact := happened.(type) {
	case domain.Connected:
		event.Body = &pb.Event_Connected{Connected: &pb.Connected{
			Subprotocol: fact.Subprotocol,
		}}
	case domain.Disconnected:
		event.Body = &pb.Event_Disconnected{Disconnected: &pb.Disconnected{
			Code: uint32(fact.Code), Reason: fact.Reason,
		}}
	case domain.CallRefused:
		event.Body = &pb.Event_CallRefused{CallRefused: &pb.CallRefused{
			Action:           fact.Action.String(),
			MessageId:        fact.MessageId.String(),
			ErrorCode:        fact.ErrorCode.String(),
			ErrorDescription: fact.ErrorDescription,
			Payload:          string(fact.Payload),
		}}
	case domain.MessageReceived:
		return event, setMessage(event, fact)
	default:
		return nil, fmt.Errorf("%w: %T", errUnknownEvent, happened)
	}

	return event, nil
}

// setMessage sets the body of event that has the name of the Action.
func setMessage(event *pb.Event, fact domain.MessageReceived) error {
	message := event.ProtoReflect()

	field := bodyOf(message.Descriptor(), fact.EventName())
	if field == nil {
		return fmt.Errorf("%w: %s", errUnknownEvent, fact.EventName())
	}

	body := message.Mutable(field).Message()

	err := setBody(body, fact)
	if err != nil {
		return fmt.Errorf("events: %s: %w", fact.EventName(), err)
	}

	return nil
}

// bodyOf returns the field of the body whose message has the name of the
// Action, or is the request of the Action.
//
//nolint:ireturn // protoreflect gives a field as an interface.
func bodyOf(
	event protoreflect.MessageDescriptor,
	action string,
) protoreflect.FieldDescriptor {
	fields := event.Oneofs().ByName(oneofBody).Fields()

	for index := range fields.Len() {
		field := fields.Get(index)
		name := string(field.Message().Name())

		if name == action || name == action+"Request" {
			return field
		}
	}

	return nil
}

// setBody sets a body from the request of the fact, and from the response
// when the body has a field for it.
func setBody(body protoreflect.Message, fact domain.MessageReceived) error {
	fields := body.Descriptor().Fields()

	if fields.ByName(fieldResponse) == nil {
		return pbconv.FromJSON(fact.Request, body.Interface())
	}

	for name, payload := range map[protoreflect.Name]json.RawMessage{
		fieldRequest: fact.Request, fieldResponse: fact.Response,
	} {
		part := body.Mutable(fields.ByName(name)).Message()

		err := pbconv.FromJSON(payload, part.Interface())
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}

	return nil
}
