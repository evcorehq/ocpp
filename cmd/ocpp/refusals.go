package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/evcorehq/ocpp16/chargepoint"
	session16 "github.com/evcorehq/ocpp16/session"
	"github.com/evcorehq/ocpp16j"
	session201 "github.com/evcorehq/ocpp201/session"
	"github.com/evcorehq/ocpp201j"
)

// refusal is a CALL that the core answered with a CALLERROR.
type refusal struct {
	stationID   string
	action      string
	messageID   string
	code        string
	description string
}

// log writes the refusal without the payload, which can hold personal data. The
// CallRefused event of the Events API has it (ADR 0036).
func (r refusal) log(ctx context.Context, logger *slog.Logger) {
	logger.With(connAttrs(ctx)...).WarnContext(ctx, "call refused",
		slog.String(stationKey, r.stationID),
		slog.String(actionKey, r.action),
		slog.String("message_id", r.messageID),
		slog.String("error_code", r.code),
		slog.String("error_description", r.description),
	)
}

// loggingRefusals16 returns a HandleFunc that logs each CALL that next answers
// with a CALLERROR for a fault of the Charge Point. The caller logs a fault of
// the core, which next returns as an error.
func loggingRefusals16(
	logger *slog.Logger,
	next session16.HandleFunc,
) session16.HandleFunc {
	return func(
		ctx context.Context,
		identity chargepoint.Identity,
		call ocpp16j.Call,
		receivedAt time.Time,
	) (ocpp16j.Message, error) {
		reply, err := next(ctx, identity, call, receivedAt)

		callError, refused := reply.(ocpp16j.CallError)
		if refused && err == nil {
			refusal{
				stationID:   string(identity),
				action:      call.Action().String(),
				messageID:   call.UniqueId().String(),
				code:        callError.ErrorCode().String(),
				description: callError.ErrorDescription(),
			}.log(ctx, logger)
		}

		return reply, err
	}
}

// loggingRefusals201 is loggingRefusals16 for OCPP 2.0.1.
func loggingRefusals201(
	logger *slog.Logger,
	next session201.HandleFunc,
) session201.HandleFunc {
	return func(
		ctx context.Context,
		identity ocpp201j.ChargingStationIdentity,
		call ocpp201j.Call,
		receivedAt time.Time,
	) (ocpp201j.Message, error) {
		reply, err := next(ctx, identity, call, receivedAt)

		callError, refused := reply.(ocpp201j.CallError)
		if refused && err == nil {
			refusal{
				stationID:   identity.Value(),
				action:      call.Action().String(),
				messageID:   call.MessageId().String(),
				code:        callError.ErrorCode().String(),
				description: callError.ErrorDescription(),
			}.log(ctx, logger)
		}

		return reply, err
	}
}
