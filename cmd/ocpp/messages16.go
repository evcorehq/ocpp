package main

import (
	"context"
	"time"

	"github.com/evcorehq/ocpp16/chargepoint"
	session16 "github.com/evcorehq/ocpp16/session"
	"github.com/evcorehq/ocpp16j"
	"github.com/evcorehq/ocppcore"
)

// received16 returns a HandleFunc that records each CALL that next answers.
func (m *messages) received16(
	next session16.HandleFunc,
) session16.HandleFunc {
	return func(
		ctx context.Context,
		identity chargepoint.Identity,
		call ocpp16j.Call,
		receivedAt time.Time,
	) (ocpp16j.Message, error) {
		var (
			answer ocpp16j.Message
			err    error
		)

		m.receive(ctx, message16(identity, call),
			func(ctx context.Context) reply {
				answer, err = next(ctx, identity, call, receivedAt)

				return reply16(answer, err)
			},
		)

		return answer, err
	}
}

// sent16 sends call with send, and records it until its answer.
//
//nolint:ireturn // The answer is a CallResult or a CallError.
func (m *messages) sent16(
	ctx context.Context,
	identity chargepoint.Identity,
	call ocpp16j.Call,
	send func(context.Context) (ocpp16j.Message, error),
) (ocpp16j.Message, error) {
	var (
		answer ocpp16j.Message
		err    error
	)

	m.send(ctx, message16(identity, call), func(ctx context.Context) reply {
		answer, err = send(ctx)

		return reply16(answer, err)
	})

	return answer, err
}

// answered16 returns an AnsweredFunc that joins the answer of a station to its
// command, then calls next.
func (m *messages) answered16(
	next session16.AnsweredFunc,
) session16.AnsweredFunc {
	return func(
		ctx context.Context,
		identity chargepoint.Identity,
		call ocppcore.PendingCall,
		answer ocpp16j.Message,
	) error {
		m.answer(ctx, message{
			stationID: string(identity),
			action:    call.Action,
			messageID: call.MessageId,
			known:     true,
			payload:   nil,
		})

		return next(ctx, identity, call, answer)
	}
}

// message16 names call.
func message16(
	identity chargepoint.Identity,
	call ocpp16j.Call,
) message {
	return message{
		stationID: string(identity),
		action:    call.Action().String(),
		messageID: call.UniqueId().String(),
		known:     call.Action().IsValid(),
		payload:   call.Payload(),
	}
}

// reply16 returns what answer and err say about a CALL.
func reply16(answer ocpp16j.Message, err error) reply {
	got := reply{err: err, code: "", description: "", payload: nil}

	switch answer := answer.(type) {
	case ocpp16j.CallResult:
		got.payload = answer.Payload()
	case ocpp16j.CallError:
		got.code = answer.ErrorCode().String()
		got.description = answer.ErrorDescription()
		got.payload = answer.ErrorDetails()
	default:
	}

	return got
}
