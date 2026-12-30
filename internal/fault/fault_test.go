//go:build !functional && !integration

package fault_test

import (
	"errors"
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
