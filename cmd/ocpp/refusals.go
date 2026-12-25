package main

import (
	"context"
	"log/slog"
)

// refusal is a CALL that the core answered with a CALLERROR.
type refusal struct {
	message

	code        string
	description string
}

// log writes the refusal without the payload, which can hold personal data. The
// CallRefused event of the Events API has it (ADR 0036).
func (r refusal) log(ctx context.Context, logger *slog.Logger) {
	logger.With(connAttrs(ctx)...).WarnContext(ctx, "call refused",
		slog.String(stationKey, r.stationID),
		slog.String(actionKey, r.action),
		slog.String(messageKey, r.messageID),
		slog.String("error_code", r.code),
		slog.String("error_description", r.description),
	)
}
