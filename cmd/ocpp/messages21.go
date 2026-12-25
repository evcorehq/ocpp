package main

import (
	"context"
	"time"

	session21 "github.com/evcorehq/ocpp21/session"
	"github.com/evcorehq/ocpp21j"
	"github.com/evcorehq/ocppcore"
)

// received21 returns a HandleFunc that records each CALL that next answers.
func (m *messages) received21(
	next session21.HandleFunc,
) session21.HandleFunc {
	return func(
		ctx context.Context,
		station ocpp21j.ChargingStationIdentity,
		call ocpp21j.Call,
		receivedAt time.Time,
	) (ocpp21j.Message, error) {
		var (
			answer ocpp21j.Message
			err    error
		)

		m.receive(ctx, message21(station, call),
			func(ctx context.Context) reply {
				answer, err = next(ctx, station, call, receivedAt)

				return reply21(answer, err)
			},
		)

		return answer, err
	}
}

// sent21 sends call with send, and records it until its answer.
//
//nolint:ireturn // The answer is a CallResult or a CallError.
func (m *messages) sent21(
	ctx context.Context,
	station ocpp21j.ChargingStationIdentity,
	call ocpp21j.Call,
	send func(context.Context) (ocpp21j.Message, error),
) (ocpp21j.Message, error) {
	var (
		answer ocpp21j.Message
		err    error
	)

	m.send(ctx, message21(station, call), func(ctx context.Context) reply {
		answer, err = send(ctx)

		return reply21(answer, err)
	})

	return answer, err
}

// answered21 returns an AnsweredFunc that joins the answer of a station to its
// command, then calls next.
func (m *messages) answered21(
	next session21.AnsweredFunc,
) session21.AnsweredFunc {
	return func(
		ctx context.Context,
		station ocpp21j.ChargingStationIdentity,
		call ocppcore.PendingCall,
		answer ocpp21j.Message,
	) error {
		m.answer(ctx, message{
			stationID: station.Value(),
			action:    call.Action,
			messageID: call.MessageId,
			known:     true,
			payload:   nil,
		})

		return next(ctx, station, call, answer)
	}
}

// message21 names call.
func message21(
	station ocpp21j.ChargingStationIdentity,
	call ocpp21j.Call,
) message {
	return message{
		stationID: station.Value(),
		action:    call.Action().String(),
		messageID: call.MessageId().String(),
		known:     call.Action().IsValid(),
		payload:   call.Payload(),
	}
}

// sendMessage21 names a SEND message.
func sendMessage21(
	station ocpp21j.ChargingStationIdentity,
	sent ocpp21j.Send,
) message {
	return message{
		stationID: station.Value(),
		action:    sent.Action().String(),
		messageID: sent.MessageId().String(),
		known:     sent.Action().IsValid(),
		payload:   sent.Payload(),
	}
}

// reply21 returns what answer and err say about a CALL.
func reply21(answer ocpp21j.Message, err error) reply {
	got := reply{err: err, code: "", description: "", payload: nil}

	switch answer := answer.(type) {
	case ocpp21j.CallResult:
		got.payload = answer.Payload()
	case ocpp21j.CallError:
		got.code = answer.ErrorCode().String()
		got.description = answer.ErrorDescription()
		got.payload = answer.ErrorDetails()
	default:
	}

	return got
}
