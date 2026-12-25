package main

import (
	"context"
	"time"

	session201 "github.com/evcorehq/ocpp201/session"
	"github.com/evcorehq/ocpp201j"
	"github.com/evcorehq/ocppcore"
)

// received201 returns a HandleFunc that records each CALL that next answers.
func (m *messages) received201(
	next session201.HandleFunc,
) session201.HandleFunc {
	return func(
		ctx context.Context,
		station ocpp201j.ChargingStationIdentity,
		call ocpp201j.Call,
		receivedAt time.Time,
	) (ocpp201j.Message, error) {
		var (
			answer ocpp201j.Message
			err    error
		)

		m.receive(ctx, message201(station, call),
			func(ctx context.Context) reply {
				answer, err = next(ctx, station, call, receivedAt)

				return reply201(answer, err)
			},
		)

		return answer, err
	}
}

// sent201 sends call with send, and records it until its answer.
//
//nolint:ireturn // The answer is a CallResult or a CallError.
func (m *messages) sent201(
	ctx context.Context,
	station ocpp201j.ChargingStationIdentity,
	call ocpp201j.Call,
	send func(context.Context) (ocpp201j.Message, error),
) (ocpp201j.Message, error) {
	var (
		answer ocpp201j.Message
		err    error
	)

	m.send(ctx, message201(station, call), func(ctx context.Context) reply {
		answer, err = send(ctx)

		return reply201(answer, err)
	})

	return answer, err
}

// answered201 returns an AnsweredFunc that joins the answer of a station to its
// command, then calls next.
func (m *messages) answered201(
	next session201.AnsweredFunc,
) session201.AnsweredFunc {
	return func(
		ctx context.Context,
		station ocpp201j.ChargingStationIdentity,
		call ocppcore.PendingCall,
		answer ocpp201j.Message,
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

// message201 names call.
func message201(
	station ocpp201j.ChargingStationIdentity,
	call ocpp201j.Call,
) message {
	return message{
		stationID: station.Value(),
		action:    call.Action().String(),
		messageID: call.MessageId().String(),
		known:     call.Action().IsValid(),
		payload:   call.Payload(),
	}
}

// reply201 returns what answer and err say about a CALL.
func reply201(answer ocpp201j.Message, err error) reply {
	got := reply{err: err, code: "", description: "", payload: nil}

	switch answer := answer.(type) {
	case ocpp201j.CallResult:
		got.payload = answer.Payload()
	case ocpp201j.CallError:
		got.code = answer.ErrorCode().String()
		got.description = answer.ErrorDescription()
		got.payload = answer.ErrorDetails()
	default:
	}

	return got
}
