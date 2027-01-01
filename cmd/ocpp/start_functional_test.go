//go:build !unit && !integration

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/evcorehq/ocppqueue"
	"github.com/evcorehq/ocppqueue/memory"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestRun_DatabaseAway(t *testing.T) {
	t.Parallel()

	err := runAway(t.Context(), func(
		context.Context, string,
	) (ocppqueue.Queue, error) {
		return memory.NewBroker().Open(), nil
	})
	if _, isConnect := errors.AsType[*pgconn.ConnectError](err); !isConnect {
		t.Errorf("run: %v, want an error of the connection", err)
	}
}

// A signal to stop can come while the core still starts. That is no failure.
func TestRun_StopDuringStart(t *testing.T) {
	t.Parallel()

	for name, queue := range map[string]ocppqueue.Queue{
		"queue": nil, "database": memory.NewBroker().Open(),
	} {
		ctx, stop := context.WithCancel(t.Context())

		err := runAway(ctx, func(
			ctx context.Context, _ string,
		) (ocppqueue.Queue, error) {
			stop()

			if queue == nil {
				return nil, fmt.Errorf("queue: %w", ctx.Err())
			}

			return queue, nil
		})
		if err != nil {
			t.Errorf("%s: %v, want none after a stop", name, err)
		}
	}
}

// runAway runs the core with a database that does not answer.
func runAway(ctx context.Context, open openQueue) error {
	values := map[string]string{
		"OCPP_DATABASE_URL": "postgres://ocpp@127.0.0.1:1/ocpp",
		"OCPP_QUEUE_URL":    "redis://127.0.0.1:1/0",
		"OCPP_API_TOKEN":    "0123456789abcdef0123456789abcdef",
	}

	return run(ctx, func(key string) (string, bool) {
		value, ok := values[key]

		return value, ok
	}, io.Discard, open)
}
