//go:build !functional && !integration

package fault_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/evcorehq/ocpp/internal/fault"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var errDatabase = errors.New("dial tcp 10.0.0.7:5432: refused")

// The caller gets the status only, and the log the text of the error.
func TestNew(t *testing.T) {
	t.Parallel()

	const text = "the core failed"

	err := fault.New(errDatabase, codes.Internal, text)

	got := status.Convert(err)
	if got.Code() != codes.Internal || got.Message() != text {
		t.Errorf("status = %v, want %s with %q", got, codes.Internal, text)
	}

	if err.Error() != errDatabase.Error() || !errors.Is(err, errDatabase) {
		t.Errorf("error = %v, want %v", err, errDatabase)
	}
}

func TestIs(t *testing.T) {
	t.Parallel()

	if !fault.Is(fault.New(errDatabase, codes.Internal, "")) ||
		fault.Is(errDatabase) {
		t.Error("want true for a fault of New only")
	}
}

// The caller gets the code of an ended context, and a text that names nothing.
func TestEnded(t *testing.T) {
	t.Parallel()

	for cause, want := range map[error]codes.Code{
		context.DeadlineExceeded: codes.DeadlineExceeded,
		context.Canceled:         codes.Canceled,
	} {
		err := fault.Ended(fmt.Errorf("10.0.0.7: %w", cause))

		got := status.Convert(err)
		if got.Code() != want || strings.Contains(got.Message(), "10.0.0.7") {
			t.Errorf("Ended(%v) = %v, want %v", cause, got, want)
		}
	}
}
