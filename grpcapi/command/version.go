package command

import (
	"encoding/json"
	"errors"
	"fmt"

	pb "github.com/evcorehq/ocppapi/command"
	"github.com/evcorehq/ocppapi/translate"
)

// errNotAnswer reports a Caller that returned another message than an answer.
var errNotAnswer = errors.New("not a CALLRESULT and not a CALLERROR")

// errVersion reports a Caller with a station of an unknown OCPP version.
var errVersion = errors.New("unknown OCPP version")

// message is one message that the CSMS sends, in one OCPP version. The message
// library of the version checks it.
type message struct {
	// frame returns the CALL with the message ID and the payload, or an error
	// when the payload breaks the spec.
	frame func(id string, payload json.RawMessage) ([]byte, error)
	// check returns an error when the payload of the CALLRESULT breaks the
	// spec, or belongs to another request.
	check  func(request, response json.RawMessage) error
	action string
}

// dialect is what the server knows of one OCPP version.
type dialect struct {
	// messages has the messages by their Action.
	messages map[string]message
	// answer reads the frame that answers a CALL. It returns the payload of a
	// CALLRESULT, or the CALLERROR.
	answer func(frame []byte) (json.RawMessage, *pb.CallError, error)
}

// dialects returns the OCPP versions of the server.
func dialects() map[translate.Version]dialect {
	return map[translate.Version]dialect{
		translate.OCPP16:  {messages: messages16(), answer: answer16},
		translate.OCPP201: {messages: messages201(), answer: answer201},
		translate.OCPP21:  {messages: messages21(), answer: answer21},
	}
}

// byAction returns the messages by their Action.
func byAction(messages ...message) map[string]message {
	found := make(map[string]message, len(messages))
	for _, message := range messages {
		found[message.action] = message
	}

	return found
}

// encode returns the frame of a CALL.
func encode(call json.Marshaler) ([]byte, error) {
	frame, err := json.Marshal(call)
	if err != nil {
		return nil, fmt.Errorf("encode the CALL: %w", err)
	}

	return frame, nil
}
